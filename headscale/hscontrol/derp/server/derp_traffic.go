package server

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"expvar"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"go4.org/mem"
	"tailscale.com/derp"
	"tailscale.com/types/key"
)

// 按客户端的 DERP 中继流量统计。
//
// tailscale.com/derp/derpserver 自带的计数器只有全局值，这里在最外层连接上
// 旁路观察：
//  1. Read/Write 累计字节（接收/发送）
//  2. 首帧是 FrameClientInfo，载荷前 32 字节就是客户端的 NodePublic，
//     据此把流量挂到具体节点
//  3. 节点的公钥在 headscale 的 nodes 表里唯一对应一个用户，面板按用户聚合
//
// 通过 expvar 的 "derp_clients" 暴露：
//
//	{"nodekey:abc...": {"sent": 123, "recv": 456, "remote": "1.2.3.4:5", "first_seen": 1700000000}}
//
// 只统计成功握手后的连接；同一节点重连时累加到同一条记录，headscale 重启清零。
const (
	clientInfoFrameType = byte(0x02) // derp.FrameClientInfo
	clientKeyOffset     = 5          // 1 字节帧类型 + 4 字节长度
)

type derpClientStat struct {
	sent      atomic.Int64
	recv      atomic.Int64
	remote    string
	firstSeen int64

	// 今日基线：headscale 不知道“今天 0 点”的累计值，所以当天第一次取
	// 快照时把当前值记为基线，此后今日流量 = 当前 - 基线。
	mu       sync.Mutex
	day      string
	baseSent int64
	baseRecv int64
}

// ClientTraffic 是单个节点今日的 DERP 收发字节。
type ClientTraffic struct {
	Sent uint64
	Recv uint64
}

// ClientTrafficSnapshot 返回各节点今日的 DERP 收发字节，key 是 "nodekey:..."。
func (d *DERPServer) ClientTrafficSnapshot() map[string]ClientTraffic {
	today := time.Now().Format("2006-01-02")
	out := make(map[string]ClientTraffic)

	derpClients.RLock()
	defer derpClients.RUnlock()

	for k, s := range derpClients.m {
		s.mu.Lock()
		if s.day != today {
			s.day = today
			s.baseSent = s.sent.Load()
			s.baseRecv = s.recv.Load()
		}
		sent := s.sent.Load() - s.baseSent
		recv := s.recv.Load() - s.baseRecv
		s.mu.Unlock()

		if sent < 0 {
			sent = 0
		}
		if recv < 0 {
			recv = 0
		}

		out[k] = ClientTraffic{Sent: uint64(sent), Recv: uint64(recv)}
	}

	return out
}

var derpClients = struct {
	sync.RWMutex
	m map[string]*derpClientStat
}{m: make(map[string]*derpClientStat)}

func init() {
	expvar.Publish("derp_clients", expvar.Func(func() any {
		derpClients.RLock()
		defer derpClients.RUnlock()

		out := make(map[string]any, len(derpClients.m))
		for k, v := range derpClients.m {
			out[k] = map[string]any{
				"sent":       v.sent.Load(),
				"recv":       v.recv.Load(),
				"remote":     v.remote,
				"first_seen": v.firstSeen,
			}
		}

		return out
	}))
}

func statFor(k key.NodePublic, remote string) *derpClientStat {
	ks := k.String()

	derpClients.Lock()
	defer derpClients.Unlock()

	if s := derpClients.m[ks]; s != nil {
		return s
	}

	s := &derpClientStat{remote: remote, firstSeen: time.Now().Unix()}
	derpClients.m[ks] = s

	return s
}

// trafficConn 包住底层连接：Read 计接收，Write 计发送。
// 首帧解析出来之前 stat 为空，那段时间的字节（握手）不计入具体节点。
type trafficConn struct {
	nc net.Conn

	mu   sync.RWMutex
	stat *derpClientStat
}

func newTrafficConn(nc net.Conn) *trafficConn {
	return &trafficConn{nc: nc}
}

func (c *trafficConn) setStat(s *derpClientStat) {
	c.mu.Lock()
	c.stat = s
	c.mu.Unlock()
}

func (c *trafficConn) currentStat() *derpClientStat {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.stat
}

func (c *trafficConn) Read(p []byte) (int, error) {
	n, err := c.nc.Read(p)
	if n > 0 {
		if s := c.currentStat(); s != nil {
			s.recv.Add(int64(n))
		}
	}

	return n, err
}

func (c *trafficConn) Write(p []byte) (int, error) {
	n, err := c.nc.Write(p)
	if n > 0 {
		if s := c.currentStat(); s != nil {
			s.sent.Add(int64(n))
		}
	}

	return n, err
}

func (c *trafficConn) Close() error                       { return c.nc.Close() }
func (c *trafficConn) LocalAddr() net.Addr                { return c.nc.LocalAddr() }
func (c *trafficConn) RemoteAddr() net.Addr               { return c.nc.RemoteAddr() }
func (c *trafficConn) SetDeadline(t time.Time) error      { return c.nc.SetDeadline(t) }
func (c *trafficConn) SetReadDeadline(t time.Time) error  { return c.nc.SetReadDeadline(t) }
func (c *trafficConn) SetWriteDeadline(t time.Time) error { return c.nc.SetWriteDeadline(t) }

// sniffReader 旁路观察首帧，解析出客户端公钥；不消费数据，只复制分析。
type sniffReader struct {
	r    io.Reader
	conn *trafficConn
	head []byte
	done bool
}

func newSniffReader(r io.Reader, conn *trafficConn) *sniffReader {
	return &sniffReader{r: r, conn: conn, head: make([]byte, 0, clientKeyOffset+derp.KeyLen)}
}

func (s *sniffReader) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if n > 0 && !s.done {
		s.head = append(s.head, p[:n]...)

		if len(s.head) >= 1 && s.head[0] != clientInfoFrameType {
			// 不是 DERP 握手，放弃识别
			s.done = true
		} else if len(s.head) >= clientKeyOffset+derp.KeyLen {
			frameLen := int(binary.BigEndian.Uint32(s.head[1:clientKeyOffset]))
			if frameLen >= derp.KeyLen {
				var raw [derp.KeyLen]byte
				copy(raw[:], s.head[clientKeyOffset:clientKeyOffset+derp.KeyLen])

				pub := key.NodePublicFromRaw32(mem.B(raw[:]))
				if !pub.IsZero() {
					s.conn.setStat(statFor(pub, s.conn.RemoteAddr().String()))
					// 解析前这些字节还没归属到任何节点，补记到接收里
					if st := s.conn.currentStat(); st != nil {
						st.recv.Add(int64(len(s.head)))
					}
				}
			}

			s.done = true
		}
	}

	return n, err
}

// wrapDERPConn 把底层连接包装成计数连接。返回的 tc 同时可以给 Accept 当写入端，
// 返回的 reader 用来构造 bufio.Reader。
//
// prefix 用于 plain TCP 路径：Hijack 返回的 bufio 可能已经预读了客户端数据，
// 重新构造 bufio 前必须把这些字节接回去，否则握手会丢数据。
func wrapDERPConn(nc net.Conn, prefix []byte) (*trafficConn, io.Reader) {
	tc := newTrafficConn(nc)

	var src io.Reader = tc
	if len(prefix) > 0 {
		src = io.MultiReader(bytes.NewReader(prefix), tc)
	}

	return tc, newSniffReader(src, tc)
}

// newDERPBufio 统一构造 Accept 需要的 bufio.ReadWriter。
func newDERPBufio(r io.Reader, w io.Writer) *bufio.ReadWriter {
	return bufio.NewReadWriter(bufio.NewReader(r), bufio.NewWriter(w))
}
