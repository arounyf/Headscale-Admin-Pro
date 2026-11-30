package hscontrol

import (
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

// 服务器网卡实时流量统计。
//
// 统计的是面向前端的宿主机网卡（host network 下就是实体网卡），每 2 秒采一次
// /proc/net/dev。网卡在「设置 → 基础设置 → 流量网卡」里选择，留空表示按默认
// 路由自动选。

const (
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
