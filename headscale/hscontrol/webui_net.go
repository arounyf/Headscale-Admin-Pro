package hscontrol

import (
	"bufio"
	"encoding/json"
	"math"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 服务器网卡流量统计。
//
// 统计的是面向前端的宿主机网卡（host network 下就是实体网卡）。
//   - 最近 3 分钟：每 2 秒采一次 /proc/net/dev，保留在内存里
//   - 60 分钟 / 24 小时 / 7 天：每分钟落一行累计值，按区间分桶算平均速率
//
// 网卡在「设置 → 基础设置 → 流量网卡」里选择，留空表示按默认路由自动选。

const (
	netHistoryPath  = "/var/lib/headscale/net-history.jsonl"
	netLiveInterval = 2 * time.Second
	netLiveWindow   = 3 * time.Minute
)

type panelNetCounters struct {
	Rx uint64
	Tx uint64
}

// panelNetDevCounters 解析 /proc/net/dev，返回每个网卡的累计收发字节。
func panelNetDevCounters() map[string]panelNetCounters {
	b, err := os.ReadFile("/proc/net/dev")
	if err != nil {
		return nil
	}

	out := make(map[string]panelNetCounters)

	for _, line := range strings.Split(string(b), "\n") {
		idx := strings.IndexByte(line, ':')
		if idx <= 0 {
			continue
		}

		name := strings.TrimSpace(line[:idx])
		fields := strings.Fields(line[idx+1:])
		if name == "" || len(fields) < 9 {
			continue
		}

		rx, err1 := strconv.ParseUint(fields[0], 10, 64)
		tx, err2 := strconv.ParseUint(fields[8], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}

		out[name] = panelNetCounters{Rx: rx, Tx: tx}
	}

	return out
}

// panelDefaultIface 取默认路由所在网卡；没有默认路由时退回第一个非 lo 网卡。
func panelDefaultIface() string {
	if b, err := os.ReadFile("/proc/net/route"); err == nil {
		for i, line := range strings.Split(string(b), "\n") {
			if i == 0 {
				continue
			}

			fields := strings.Fields(line)
			if len(fields) >= 2 && fields[1] == "00000000" {
				return fields[0]
			}
		}
	}

	for name := range panelNetDevCounters() {
		if name != "lo" {
			return name
		}
	}

	return ""
}

// panelMonitorIface 返回当前统计的网卡名。设置里选的那张网卡如果已经不存在，
// 自动退回默认路由网卡，避免图表因为拔网卡/改网卡名永远空着。
func panelMonitorIface() string {
	iface := strings.TrimSpace(readPanelSettings()["MONITOR_IFACE"])
	counters := panelNetDevCounters()

	if iface != "" {
		if _, ok := counters[iface]; ok {
			return iface
		}
	}

	return panelDefaultIface()
}

// panelNetInterfaces 给设置页的网卡下拉框用。
func panelNetInterfaces() []map[string]any {
	ifaces, err := net.Interfaces()
	if err != nil {
		return []map[string]any{}
	}

	counters := panelNetDevCounters()
	out := make([]map[string]any, 0, len(ifaces))

	for _, iface := range ifaces {
		if iface.Name == "lo" {
			continue
		}

		c := counters[iface.Name]
		out = append(out, map[string]any{
			"name":     iface.Name,
			"up":       iface.Flags&net.FlagUp != 0,
			"rx_bytes": c.Rx,
			"tx_bytes": c.Tx,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		ui, _ := out[i]["up"].(bool)
		uj, _ := out[j]["up"].(bool)
		if ui != uj {
			return ui
		}

		return panelString(out[i]["name"]) < panelString(out[j]["name"])
	})

	return out
}

// ---------- 实时流量 ----------

type netLivePoint struct {
	TS   int64   `json:"ts"`
	Sent float64 `json:"sent"`
	Recv float64 `json:"recv"`
}

var (
	netLiveMu     sync.Mutex
	netLiveSeries []netLivePoint
	netLiveIface  string
	netLivePrevRx uint64
	netLivePrevTx uint64
	netLivePrevTS int64
)

// NetLiveLoop 每 2 秒采一次服务器网卡速率。
func (h *Headscale) NetLiveLoop() {
	ticker := time.NewTicker(netLiveInterval)
	defer ticker.Stop()

	for range ticker.C {
		h.sampleNetLive()
	}
}

func (h *Headscale) sampleNetLive() {
	iface := panelMonitorIface()
	c, ok := panelNetDevCounters()[iface]
	if iface == "" || !ok {
		return
	}

	now := time.Now()

	netLiveMu.Lock()
	defer netLiveMu.Unlock()

	if iface != netLiveIface {
		// 换网卡后旧基线没有可比性，重新开始一条曲线。
		netLiveSeries = nil
		netLivePrevRx, netLivePrevTx, netLivePrevTS = 0, 0, 0
		netLiveIface = iface
	}

	if netLivePrevTS > 0 {
		if dt := now.Unix() - netLivePrevTS; dt > 0 {
			var drx, dtx uint64
			if c.Rx >= netLivePrevRx {
				drx = c.Rx - netLivePrevRx
			}
			if c.Tx >= netLivePrevTx {
				dtx = c.Tx - netLivePrevTx
			}

			netLiveSeries = append(netLiveSeries, netLivePoint{
				TS:   now.Unix(),
				Sent: math.Round(float64(dtx)/float64(dt)*10) / 10,
				Recv: math.Round(float64(drx)/float64(dt)*10) / 10,
			})
		}
	}

	netLivePrevRx, netLivePrevTx, netLivePrevTS = c.Rx, c.Tx, now.Unix()

	cutoff := now.Add(-netLiveWindow).Unix()
	trim := 0
	for trim < len(netLiveSeries) && netLiveSeries[trim].TS < cutoff {
		trim++
	}
	if trim > 0 {
		netLiveSeries = netLiveSeries[trim:]
	}
}

// WebNetLive GET /api/web/net_live
func (h *Headscale) WebNetLive(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webRequireManager(w, r); !ok {
		return
	}

	netLiveMu.Lock()
	labels := make([]string, 0, len(netLiveSeries))
	sent := make([]float64, 0, len(netLiveSeries))
	recv := make([]float64, 0, len(netLiveSeries))

	for _, p := range netLiveSeries {
		labels = append(labels, time.Unix(p.TS, 0).Format("15:04:05"))
		sent = append(sent, p.Sent)
		recv = append(recv, p.Recv)
	}

	curSent, curRecv := 0.0, 0.0
	if n := len(netLiveSeries); n > 0 {
		curSent = netLiveSeries[n-1].Sent
		curRecv = netLiveSeries[n-1].Recv
	}
	iface := netLiveIface
	netLiveMu.Unlock()

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "data": map[string]any{
		"labels":     labels,
		"sent":       sent,
		"recv":       recv,
		"sent_speed": curSent,
		"recv_speed": curRecv,
		"iface":      iface,
		"available":  len(labels) > 1,
	}})
}

// ---------- 历史流量 ----------

type netHistorySample struct {
	TS    int64  `json:"ts"`
	Iface string `json:"iface"`
	Rx    uint64 `json:"rx"`
	Tx    uint64 `json:"tx"`
}

// NetHistoryLoop 每分钟落一行网卡累计值，供历史趋势图使用。
func (h *Headscale) NetHistoryLoop() {
	// 先落一个基线，重启后第一分钟就有可用的差值，不用等两次采样。
	h.recordNetHistory()

	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		h.recordNetHistory()
	}
}

func (h *Headscale) recordNetHistory() {
	iface := panelMonitorIface()
	c, ok := panelNetDevCounters()[iface]
	if iface == "" || !ok {
		return
	}

	line, err := json.Marshal(netHistorySample{
		TS:    time.Now().Unix(),
		Iface: iface,
		Rx:    c.Rx,
		Tx:    c.Tx,
	})
	if err != nil {
		return
	}

	f, err := os.OpenFile(netHistoryPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}

	_, _ = f.Write(append(line, '\n'))
	_ = f.Close()

	trimNetHistory(time.Now())
}

// trimNetHistory 文件超过 5MB 时只保留最近 35 天，避免长期运行无限增长。
func trimNetHistory(now time.Time) {
	info, err := os.Stat(netHistoryPath)
	if err != nil || info.Size() < 5<<20 {
		return
	}

	f, err := os.Open(netHistoryPath)
	if err != nil {
		return
	}

	cutoff := now.Add(-35 * 24 * time.Hour).Unix()
	var keep [][]byte

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		var p netHistorySample
		if json.Unmarshal(scanner.Bytes(), &p) == nil && p.TS >= cutoff {
			keep = append(keep, append([]byte(nil), scanner.Bytes()...))
		}
	}
	_ = f.Close()

	tmp := netHistoryPath + ".tmp"

	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}

	for _, line := range keep {
		_, _ = out.Write(append(line, '\n'))
	}
	_ = out.Close()

	_ = os.Rename(tmp, netHistoryPath)
}

// WebNetTraffic GET /api/web/net_traffic?range=24h
func (h *Headscale) WebNetTraffic(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webRequireManager(w, r); !ok {
		return
	}

	spec, ok := derpRanges[r.URL.Query().Get("range")]
	if !ok {
		spec = derpRanges["24h"]
	}

	now := time.Now()
	start := now.Add(-spec.window).Unix()
	iface := panelMonitorIface()

	var points []netHistorySample

	if f, err := os.Open(netHistoryPath); err == nil {
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			var p netHistorySample
			if err := json.Unmarshal(scanner.Bytes(), &p); err == nil &&
				p.TS >= start && p.Iface == iface {
				points = append(points, p)
			}
		}
		_ = f.Close()
	}

	type bucketAcc struct {
		sent, recv float64
		bytesSent  uint64
		bytesRecv  uint64
		n          int
	}

	agg := map[int64]*bucketAcc{}
	var totalSent, totalRecv uint64

	for i := 1; i < len(points); i++ {
		dt := points[i].TS - points[i-1].TS
		if dt <= 0 {
			continue
		}

		var ds, dr uint64
		if points[i].Tx > points[i-1].Tx {
			ds = points[i].Tx - points[i-1].Tx
		}
		if points[i].Rx > points[i-1].Rx {
			dr = points[i].Rx - points[i-1].Rx
		}

		totalSent += ds
		totalRecv += dr

		b := points[i].TS / int64(spec.bucket.Seconds()) * int64(spec.bucket.Seconds())
		acc := agg[b]
		if acc == nil {
			acc = &bucketAcc{}
			agg[b] = acc
		}
		acc.sent += float64(ds) / float64(dt)
		acc.recv += float64(dr) / float64(dt)
		acc.bytesSent += ds
		acc.bytesRecv += dr
		acc.n++
	}

	keys := make([]int64, 0, len(agg))
	for k := range agg {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })

	layout := "15:04"
	if spec.window > 24*time.Hour {
		layout = "01-02 15:04"
	}

	labels := make([]string, 0, len(keys))
	tsList := make([]int64, 0, len(keys))
	sent := make([]float64, 0, len(keys))
	recv := make([]float64, 0, len(keys))
	sentBytes := make([]uint64, 0, len(keys))
	recvBytes := make([]uint64, 0, len(keys))

	for _, k := range keys {
		acc := agg[k]
		labels = append(labels, time.Unix(k, 0).Format(layout))
		tsList = append(tsList, k)
		sent = append(sent, math.Round(acc.sent/float64(acc.n)*10)/10)
		recv = append(recv, math.Round(acc.recv/float64(acc.n)*10)/10)
		sentBytes = append(sentBytes, acc.bytesSent)
		recvBytes = append(recvBytes, acc.bytesRecv)
	}

	curSent, curRecv := 0.0, 0.0
	if n := len(sent); n > 0 {
		curSent = sent[n-1]
		curRecv = recv[n-1]
	}

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "data": map[string]any{
		"labels":     labels,
		"ts":         tsList,
		"sent":       sent,
		"recv":       recv,
		"sent_bytes": sentBytes,
		"recv_bytes": recvBytes,
		"sent_speed": curSent,
		"recv_speed": curRecv,
		"total_sent": totalSent,
		"total_recv": totalRecv,
		"iface":      iface,
		"available":  len(labels) > 1,
	}})
}
