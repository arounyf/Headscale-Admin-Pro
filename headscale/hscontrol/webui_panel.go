package hscontrol

import (
	"bufio"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/rs/zerolog/log"
	"golang.org/x/crypto/scrypt"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gopkg.in/yaml.v3"

	v1 "github.com/juanfont/headscale/gen/go/headscale/v1"
	"github.com/juanfont/headscale/hscontrol/types"
	"tailscale.com/types/opt"
)

// 面板（原 Flask Admin-Pro）页面的兼容 API。
//
// 面板前端搬到 /web 下之后，页面里的 AJAX 路径仍然是 /api/node/...、
// /api/user/... 这些。这里按面板原来的返回格式（code 是字符串 "0"）实现一遍，
// 页面本身不用改。
//
// 和 Flask 版的差别只有一处是有意的：headscale 现在就活在同一个进程里，
// 所以「启停 headscale」这类操作不再有独立的对象 —— 详情见 PanelSwitchHeadscale。

func panelRes(w http.ResponseWriter, code, msg string, data any) {
	webJSON(w, http.StatusOK, map[string]any{"code": code, "msg": msg, "data": data})
}

// panelTable 返回 layui table 的数据形态。count 是分页总数，totalRow.count
// 是当前页行数 —— 前端模板里 `{{= d.TOTAL_ROW.count }}` 读的就是后者。
func panelTable(w http.ResponseWriter, data []map[string]any, count int) {
	webJSON(w, http.StatusOK, map[string]any{
		"code":  "0",
		"msg":   "获取成功",
		"count": count,
		"totalRow": map[string]any{
			"count": len(data),
		},
		"data": data,
	})
}

// panelCtx 是面板兼容接口的请求上下文。
type panelCtx struct {
	user      *types.User
	admin     types.UserAdminFields
	userMode  bool // 管理员切到「用户模式」后按普通用户过滤
	isManager bool // 能看全部数据的唯一条件：role=manager 且不在用户模式
}

func (h *Headscale) panelCtx(r *http.Request) (panelCtx, bool) {
	sess, ok := h.parseWebSession(r)
	if !ok {
		return panelCtx{}, false
	}

	user, err := h.state.GetUserByID(types.UserID(sess.UID))
	if err != nil {
		return panelCtx{}, false
	}

	admin, _ := h.state.UserAdminFieldsByName(user.Name)

	return panelCtx{
		user:      user,
		admin:     admin,
		userMode:  sess.Mode == "user",
		isManager: admin.Role == "manager" && sess.Mode != "user",
	}, true
}

// requireManager 处理「需要管理员」的接口。返回 false 时响应已经写好。
// panelLog 记录一条面板操作日志（异步，挂在操作者名下）。
// panelLog 记一条成功的面板操作审计。
// action/target 用稳定代码和对象名，detail 是原来给人看的中文描述。
func (h *Headscale) panelLog(ctx panelCtx, r *http.Request, action, target, detail string) {
	uid := uint(ctx.user.ID)
	h.recordAudit(&uid, action, target, "success", detail, webClientIP(r))
}

// panelUserName 返回用户 ID 对应的名字，用于日志描述。
func (h *Headscale) panelUserName(id uint64) string {
	u, err := h.state.GetUserByID(types.UserID(id))
	if err != nil {
		return fmt.Sprintf("ID:%d", id)
	}
	return u.Name
}

func panelRequireManager(w http.ResponseWriter, ctx panelCtx) bool {
	if ctx.isManager {
		return true
	}
	panelRes(w, "1", "需要管理员权限", nil)

	return false
}

// showUser 判断某用户的数据是否对当前会话可见。
func (c panelCtx) showUser(id uint) bool {
	return c.isManager || id == c.user.ID
}

func panelPage(r *http.Request) (int, int, int) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if page < 1 {
		page = 1
	}
	// limit < 0 表示「显示全部」：不分页，返回一整页。
	if limit < 0 {
		return page, 0, 0
	}
	if limit == 0 {
		limit = 10
	}
	if limit > 500 {
		limit = 500
	}

	return page, limit, (page - 1) * limit
}

// panelSortParams 读取前端 el-table 的排序参数。
// el-table 给的是 ascending/descending，这里统一成 asc/desc；
// 没点过排序时返回空 order，调用方使用该列表的默认顺序。
func panelSortParams(r *http.Request) (string, string) {
	// 列名保留原样：行数据的键是 camelCase（userName、nodeName、lastTime），
	// 转小写后 panelSortRows 取不到值，排序会静默失效。
	key := strings.TrimSpace(r.URL.Query().Get("sort"))
	order := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("order")))

	switch order {
	case "ascending":
		order = "asc"
	case "descending":
		order = "desc"
	}
	if order != "asc" && order != "desc" {
		return key, ""
	}

	return key, order
}

func panelNumber(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint:
		return float64(x), true
	case uint64:
		return float64(x), true
	case float64:
		return x, true
	default:
		return 0, false
	}
}

func panelString(v any) string {
	switch x := v.(type) {
	case string:
		return strings.ToLower(x)
	case bool:
		if x {
			return "1"
		}

		return "0"
	case nil:
		return ""
	default:
		return strings.ToLower(fmt.Sprint(x))
	}
}

func panelCompare(a, b any) int {
	af, aok := panelNumber(a)
	bf, bok := panelNumber(b)
	if aok && bok {
		switch {
		case af < bf:
			return -1
		case af > bf:
			return 1
		default:
			return 0
		}
	}

	return strings.Compare(panelString(a), panelString(b))
}

// panelSortRows 按列排序；key 或 order 为空时保留 rows 现有顺序。
func panelSortRows(rows []map[string]any, key, order string) {
	if key == "" || order == "" {
		return
	}
	desc := order == "desc"

	sort.SliceStable(rows, func(i, j int) bool {
		c := panelCompare(rows[i][key], rows[j][key])
		if desc {
			return c > 0
		}

		return c < 0
	})
}

// panelIPKey 取行里第一个 IPv4 转成整数，用于 IP 列排序；
// 没有 IPv4 时退回 0，按字符串顺序排在后面。
func panelIPKey(v any) uint32 {
	for _, part := range strings.Split(panelString(v), ",") {
		ip := net.ParseIP(strings.TrimSpace(part))
		if ip != nil && ip.To4() != nil {
			return binary.BigEndian.Uint32(ip.To4())
		}
	}

	return 0
}

// panelISOFromWall 把面板存的裸墙钟串转成带偏移的 RFC3339。
// 前端倒计时（util.countdown）必须拿到带时区的时间才能算对，否则不在
// 该时区的浏览者会按自己的时区解析，倒计时整体偏移。
func panelISOFromWall(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}

	// 库里的值可能是裸墙钟、带偏移的墙钟，或 RFC3339，逐个试
	layouts := []string{
		"2006-01-02 15:04:05",
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02 15:04:05.999999Z07:00",
		"2006-01-02 15:04:05.999999",
		time.RFC3339Nano,
	}

	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, v, time.Local); err == nil {
			return t.Format(time.RFC3339)
		}
	}

	return ""
}

// panelOptionalPage 只在请求显式带 page/limit 时才分页。
// 老页面（page:false）不传参数，仍然拿全量数据，行为不变。
func panelOptionalPage(r *http.Request) (int, int) {
	q := r.URL.Query()
	if q.Get("page") == "" && q.Get("limit") == "" {
		return 0, 0
	}

	_, limit, offset := panelPage(r)

	return limit, offset
}

// panelPageSlice 按 limit/offset 切一页；limit<=0 表示不分页。
func panelPageSlice(rows []map[string]any, limit, offset int) []map[string]any {
	if limit <= 0 {
		return rows
	}

	total := len(rows)

	if offset > total {
		offset = total
	}

	end := offset + limit
	if end > total {
		end = total
	}

	return rows[offset:end]
}

func panelTS(ts *timestamppb.Timestamp) string {
	if ts == nil {
		return ""
	}

	return ts.AsTime().Local().Format("2006-01-02 15:04:05")
}

// panelOptBool 把 Tailscale 的三态布尔转成 "true" / "false" / ""，
// 空字符串表示客户端没有上报。
func panelOptBool(v opt.Bool) string {
	if b, ok := v.Get(); ok {
		if b {
			return "true"
		}

		return "false"
	}

	return ""
}

// panelFlag 把库里的 "1"/"0"/"true"/"on" 统一成页面模板认识的 "1"/"0"。
func panelFlag(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "on", "yes":
		return "1"
	default:
		return "0"
	}
}

// ---------------- 概览 ----------------

// PanelInitData GET /api/user/init_data
func (h *Headscale) PanelInitData(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	nodes := nodesToProto(h.state, h.state.ListNodes())
	routeCount := 0

	nodeCount := 0

	for _, n := range nodes {
		if !ctx.isManager && (n.GetUser() == nil || n.GetUser().GetId() != uint64(ctx.user.ID)) {
			continue
		}
		nodeCount++

		routeCount += len(n.GetApprovedRoutes())
	}

	created := ""
	if !ctx.user.CreatedAt.IsZero() {
		created = ctx.user.CreatedAt.Local().Format("2006-01-02 15:04:05")
	}

	// 用户数与密钥数：管理员看全站，用户模式/普通用户只算自己的
	userCount := 1
	if ctx.isManager {
		if users, err := h.state.ListAllUsers(); err == nil {
			userCount = len(users)
		}
	}

	keyCount := 0
	if resp, err := newHeadscaleV1APIServer(h).ListPreAuthKeys(r.Context(), &v1.ListPreAuthKeysRequest{}); err == nil {
		for _, k := range resp.GetPreAuthKeys() {
			if k.GetUser() == nil {
				continue
			}
			if ctx.isManager || k.GetUser().GetName() == ctx.user.Name {
				keyCount++
			}
		}
	}

	panelRes(w, "0", "查询成功", map[string]any{
		"node_count":  nodeCount,
		"route_count": routeCount,
		"user_count":  userCount,
		"key_count":   keyCount,
		"created_at":  created,
		"expire":      trimZone(ctx.admin.Expire),
		"expire_iso":  panelISOFromWall(ctx.admin.Expire),
	})
}

// ---------------- 节点 ----------------

// PanelNodes GET /api/node/getNodes
func (h *Headscale) PanelNodes(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search_name")))
	filterUser := strings.TrimSpace(r.URL.Query().Get("filter_user"))
	filterTag := strings.TrimSpace(r.URL.Query().Get("filter_tag"))
	filterStatus := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("filter_status")))
	filterRoute := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("filter_route")))

	resp, err := newHeadscaleV1APIServer(h).ListNodes(r.Context(), &v1.ListNodesRequest{})
	if err != nil {
		panelRes(w, "1", err.Error(), nil)
		return
	}

	exitRoutes := map[string]bool{"0.0.0.0/0": true, "::/0": true}
	rows := make([]map[string]any, 0, len(resp.GetNodes()))

	for _, n := range resp.GetNodes() {
		userID := uint64(0)
		userName := "-"
		if n.GetUser() != nil {
			userID = n.GetUser().GetId()
			userName = n.GetUser().GetName()
		}

		if !ctx.showUser(uint(userID)) {
			continue
		}

		name := n.GetGivenName()
		if name == "" {
			name = n.GetName()
		}

		ipJoined := strings.Join(n.GetIpAddresses(), ", ")
		tags := n.GetTags()

		// 搜索同时匹配节点名、注册名、IP 和用户名；面板旧版只匹配用户名，
		// 节点多了以后几乎没法用。
		if search != "" {
			haystack := strings.ToLower(strings.Join([]string{name, n.GetName(), ipJoined, userName}, " "))
			if !strings.Contains(haystack, search) {
				continue
			}
		}

		if filterUser != "" {
			if filterUser == "tag-owned" {
				if len(tags) == 0 {
					continue
				}
			} else if userName != filterUser {
				continue
			}
		}

		if filterTag != "" {
			found := false

			for _, tag := range tags {
				if tag == filterTag {
					found = true
					break
				}
			}

			if !found {
				continue
			}
		}

		if filterStatus == "online" && !n.GetOnline() {
			continue
		}

		if filterStatus == "offline" && n.GetOnline() {
			continue
		}

		approved := n.GetApprovedRoutes()
		hasSubnet := false

		for _, route := range approved {
			if !exitRoutes[route] {
				hasSubnet = true
				break
			}
		}

		hasExit := hasExitRoute(approved)

		switch filterRoute {
		case "exit":
			if !hasExit {
				continue
			}
		case "subnet":
			if !hasSubnet {
				continue
			}
		case "none":
			if hasExit || hasSubnet {
				continue
			}
		}

		host := n.GetHostInfo()

		rows = append(rows, map[string]any{
			"id":             n.GetId(),
			"userName":       userName,
			"tags":           tags,
			"isTagged":       len(tags) > 0,
			"name":           name,
			"ip":             ipJoined,
			"lastTime":       panelTS(n.GetLastSeen()),
			"createTime":     panelTS(n.GetCreatedAt()),
			"expiry":         panelTS(n.GetExpiry()),
			"OS":             host.GetOs(),
			"Client":         host.GetIpnVersion(),
			"online":         n.GetOnline(),
			"isExitNode":     hasExit,
			"hasSubnets":     hasSubnet,
			"approvedRoutes": strings.Join(approved, ", "),
		})
	}

	sortKey, order := panelSortParams(r)
	if order == "" {
		// 默认：在线节点在前；同为在线按最后在线时间倒序；最后按 IP。
		sort.SliceStable(rows, func(i, j int) bool {
			ai, _ := rows[i]["online"].(bool)
			aj, _ := rows[j]["online"].(bool)
			if ai != aj {
				return ai
			}

			li := panelString(rows[i]["lastTime"])
			lj := panelString(rows[j]["lastTime"])
			if li != lj {
				return li > lj
			}

			return panelIPKey(rows[i]["ip"]) < panelIPKey(rows[j]["ip"])
		})
	} else if sortKey == "ip" {
		desc := order == "desc"

		sort.SliceStable(rows, func(i, j int) bool {
			a, b := panelIPKey(rows[i]["ip"]), panelIPKey(rows[j]["ip"])
			if desc {
				return a > b
			}

			return a < b
		})
	} else {
		panelSortRows(rows, sortKey, order)
	}

	limit, offset := panelOptionalPage(r)
	total := len(rows)

	panelTable(w, panelPageSlice(rows, limit, offset), total)
}

func hasExitRoute(routes []string) bool {
	for _, route := range routes {
		if route == "0.0.0.0/0" || route == "::/0" {
			return true
		}
	}

	return false
}

// PanelNodeRename POST /api/node/rename
func (h *Headscale) PanelNodeRename(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	_ = r.ParseForm()

	var id uint64

	fmt.Sscanf(r.FormValue("nodeId"), "%d", &id)

	name := strings.TrimSpace(r.FormValue("nodeName"))
	if name == "" {
		panelRes(w, "1", "节点名称不能为空", nil)
		return
	}

	node, ok := h.state.GetNodeByID(types.NodeID(id))
	if !ok {
		panelRes(w, "1", "节点不存在", nil)
		return
	}
	if !ctx.showUser(node.UserID().Get()) {
		panelRes(w, "1", "非法请求", nil)
		return
	}

	if _, err := newHeadscaleV1APIServer(h).RenameNode(r.Context(), &v1.RenameNodeRequest{NodeId: id, NewName: name}); err != nil {
		panelRes(w, "1", err.Error(), nil)

		return
	}

	h.panelLog(ctx, r, "node.rename", node.Proto().GetName(), "重命名节点为："+name)
	panelRes(w, "0", "更新成功", nil)
}

// PanelNodeDelete POST /api/node/delete
func (h *Headscale) PanelNodeDelete(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	_ = r.ParseForm()

	var id uint64

	fmt.Sscanf(r.FormValue("NodeId"), "%d", &id)

	node, ok := h.state.GetNodeByID(types.NodeID(id))
	if !ok {
		panelRes(w, "1", "节点不存在", nil)
		return
	}
	if !ctx.showUser(node.UserID().Get()) {
		panelRes(w, "1", "非法请求", nil)
		return
	}

	nodeName := node.Proto().GetName()

	if _, err := newHeadscaleV1APIServer(h).DeleteNode(r.Context(), &v1.DeleteNodeRequest{NodeId: id}); err != nil {
		panelRes(w, "1", err.Error(), nil)

		return
	}

	h.panelLog(ctx, r, "node.delete", nodeName, "删除节点："+nodeName)
	panelRes(w, "0", "删除成功", nil)
}

// PanelNodeSetTags POST /api/node/set_tags
func (h *Headscale) PanelNodeSetTags(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	if !panelRequireManager(w, ctx) {
		return
	}

	_ = r.ParseForm()

	var id uint64

	fmt.Sscanf(r.FormValue("node_id"), "%d", &id)

	raw := strings.TrimSpace(r.FormValue("tags"))

	var tags []string

	if raw != "" {
		for _, t := range strings.Split(raw, ",") {
			t = strings.TrimSpace(t)
			if t != "" && !containsString(tags, t) {
				tags = append(tags, t)
			}
		}
	}

	if len(tags) == 0 {
		panelRes(w, "1", "至少需要一个标签 —— headscale 不允许把节点标签清空", nil)

		return
	}

	if _, err := newHeadscaleV1APIServer(h).SetTags(r.Context(), &v1.SetTagsRequest{NodeId: id, Tags: tags}); err != nil {
		panelRes(w, "1", panelHeadscaleErr(err), nil)

		return
	}

	nodeName := fmt.Sprintf("ID:%d", id)
	if n, ok := h.state.GetNodeByID(types.NodeID(id)); ok {
		nodeName = n.Proto().GetName()
	}
	h.panelLog(ctx, r, "node.tags", nodeName, fmt.Sprintf("设置节点标签：%s -> %s", nodeName, strings.Join(tags, ",")))
	panelRes(w, "0", "标签已更新", nil)
}

// PanelNodeExpire POST /api/node/expire —— 设置节点 Key 的到期时间。
// disable_expiry=1 表示永不过期；不传 expiry 表示立即过期。
func (h *Headscale) PanelNodeExpire(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	if !panelRequireManager(w, ctx) {
		return
	}

	_ = r.ParseForm()

	var id uint64

	fmt.Sscanf(r.FormValue("node_id"), "%d", &id)

	node, ok := h.state.GetNodeByID(types.NodeID(id))
	if !ok {
		panelRes(w, "1", "节点不存在", nil)
		return
	}

	req := &v1.ExpireNodeRequest{NodeId: id}
	raw := strings.TrimSpace(r.FormValue("expiry"))
	detail := "节点立即过期"

	switch {
	case r.FormValue("disable_expiry") == "1",
		strings.EqualFold(r.FormValue("disable_expiry"), "true"):
		req.DisableExpiry = true
		detail = "节点永不过期"
	case raw != "":
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			t, err = time.ParseInLocation("2006-01-02 15:04:05", raw, time.Local)
		}
		if err != nil {
			panelRes(w, "1", "到期时间格式不正确", nil)
			return
		}

		req.Expiry = timestamppb.New(t)
		detail = "节点到期时间改为 " + t.Local().Format("2006-01-02 15:04:05")
	}

	resp, err := newHeadscaleV1APIServer(h).ExpireNode(r.Context(), req)
	if err != nil {
		panelRes(w, "1", panelHeadscaleErr(err), nil)
		return
	}

	name := node.Proto().GetName()
	h.panelLog(ctx, r, "node.expire", name, detail)
	panelRes(w, "0", "到期时间已更新", map[string]any{
		"expiry": panelTS(resp.GetNode().GetExpiry()),
	})
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}

	return false
}

// panelHeadscaleErr 把 API 错误整成一句话，标签错误再补上「去哪儿修」。
func panelHeadscaleErr(err error) string {
	msg := err.Error()
	if strings.Contains(msg, "requested tags") && strings.Contains(msg, "invalid or not permitted") {
		msg += "（该标签需要先在 ACL 的 tagOwners 里声明）"
	}

	return msg
}

// PanelNodeInfo POST /api/node/node_info
func (h *Headscale) PanelNodeInfo(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	_ = r.ParseForm()

	var id uint64

	fmt.Sscanf(r.FormValue("NodeId"), "%d", &id)

	node, ok := h.state.GetNodeByID(types.NodeID(id))
	if !ok {
		panelRes(w, "1", "节点不存在", nil)
		return
	}
	if !ctx.showUser(node.UserID().Get()) {
		panelRes(w, "1", "非法请求", nil)
		return
	}

	protoNode := node.Proto()
	host := protoNode.GetHostInfo()

	userName := "-"
	userEmail := ""
	if protoNode.GetUser() != nil {
		userName = protoNode.GetUser().GetName()
		userEmail = protoNode.GetUser().GetEmail()
	}

	ipv4, ipv6 := "", ""

	for _, ip := range protoNode.GetIpAddresses() {
		if strings.Contains(ip, ":") {
			ipv6 = ip
		} else {
			ipv4 = ip
		}
	}

	shortDomain := protoNode.GetGivenName()
	if shortDomain == "" {
		shortDomain = protoNode.GetName()
	}

	fqdn := ""
	if h.cfg.DNSConfig.MagicDNS && h.cfg.DNSConfig.BaseDomain != "" && shortDomain != "" {
		fqdn = shortDomain + "." + h.cfg.DNSConfig.BaseDomain
	}

	// 连通性信息直接来自节点上报的 Endpoints 和 Hostinfo.NetInfo。
	// headscale 只剔除了 DERP 延迟，其它字段都保留，不需要像 headplane
	// 那样额外跑一个 agent 节点。
	endpoints := make([]string, 0, node.Endpoints().Len())
	for _, ep := range node.Endpoints().All() {
		endpoints = append(endpoints, ep.String())
	}

	netInfo := map[string]any{}
	if hi := node.Hostinfo(); hi.Valid() {
		if ni := hi.NetInfo(); ni.Valid() {
			netInfo = map[string]any{
				"preferredDerp":         int(ni.PreferredDERP()),
				"linkType":              ni.LinkType(),
				"mappingVariesByDestIP": panelOptBool(ni.MappingVariesByDestIP()),
				"workingIPv6":           panelOptBool(ni.WorkingIPv6()),
				"workingUDP":            panelOptBool(ni.WorkingUDP()),
				"upnp":                  panelOptBool(ni.UPnP()),
				"pmp":                   panelOptBool(ni.PMP()),
				"pcp":                   panelOptBool(ni.PCP()),
				"havePortMap":           ni.HavePortMap(),
				"firewallMode":          ni.FirewallMode(),
			}
		}
	}

	row := map[string]any{
		"id": id, "online": protoNode.GetOnline(), "expiry": panelTS(protoNode.GetExpiry()),
		"name": protoNode.GetGivenName(), "hostname": protoNode.GetName(),
		"userName": userName, "userEmail": userEmail, "isTagged": node.IsTagged(),
		"tags": protoNode.GetTags(), "ipv4": ipv4, "ipv6": ipv6,
		"shortDomain": shortDomain, "fqdn": fqdn,
		"Client": host.GetIpnVersion(), "OS": host.GetOs(), "OSVersion": host.GetOsVersion(),
		"Distro": host.GetDistro(), "DistroVersion": host.GetDistroVersion(),
		"Machine": host.GetMachine(), "DeviceModel": host.GetDeviceModel(), "GoVersion": host.GetGoVersion(),
		"Routes":    strings.Join(protoNode.GetApprovedRoutes(), ", "),
		"createdAt": panelTS(protoNode.GetCreatedAt()), "lastSeen": panelTS(protoNode.GetLastSeen()),
		"endpoints": endpoints, "netInfo": netInfo,
	}
	panelTable(w, []map[string]any{row}, 1)
}

// PanelNodeRegister POST /api/node/register —— 用 nodekey 注册一个新节点。
func (h *Headscale) PanelNodeRegister(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	_ = r.ParseForm()

	key := strings.TrimSpace(r.FormValue("nodekey"))
	if key == "" {
		panelRes(w, "1", "缺少 nodekey", nil)
		return
	}

	// 节点数限制走 users.node 列；空值当作不限制。
	limit, _ := strconv.Atoi(strings.TrimSpace(ctx.admin.Node))
	if limit > 0 {
		count := 0

		for _, n := range nodesToProto(h.state, h.state.ListNodes()) {
			if n.GetUser() != nil && n.GetUser().GetId() == uint64(ctx.user.ID) {
				count++
			}
		}
		if count >= limit {
			panelRes(w, "2", "超过此用户节点限制", nil)

			return
		}
	}

	resp, err := newHeadscaleV1APIServer(h).RegisterNode(r.Context(), &v1.RegisterNodeRequest{
		User: ctx.user.Name,
		Key:  key,
	})
	if err != nil {
		panelRes(w, "1", panelHeadscaleErr(err), nil)

		return
	}

	ip := ""
	if n := resp.GetNode(); n != nil && len(n.GetIpAddresses()) > 0 {
		ip = n.GetIpAddresses()[0]
	}

	h.panelLog(ctx, r, "node.register", ip, "节点添加成功。节点IP："+ip)
	panelRes(w, "0", "节点添加成功", map[string]any{"ip": ip})
}

// PanelTagOptions GET /api/node/tag_options —— ACL tagOwners 里声明过的标签。
func (h *Headscale) PanelTagOptions(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	if !panelRequireManager(w, ctx) {
		return
	}

	resp, err := newHeadscaleV1APIServer(h).GetPolicy(r.Context(), &v1.GetPolicyRequest{})
	if err != nil {
		panelRes(w, "1", panelHeadscaleErr(err), []string{})

		return
	}

	tags := resp.GetTags()
	if tags == nil {
		tags = []string{}
	}
	panelRes(w, "0", "获取成功", tags)
}

// PanelTopNodes GET /api/node/topNodes：按用户汇总的节点统计（控制台使用情况表格）。
//
// 直接用 GetUsage 的聚合结果：节点/在线/路由和今日 DERP 收发都在里面，
// 和「数据统计」卡片的口径一致，不用自己再数一遍。
func (h *Headscale) PanelTopNodes(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	resp, err := newHeadscaleV1APIServer(h).GetUsage(r.Context(), &v1.GetUsageRequest{})
	if err != nil {
		panelRes(w, "1", err.Error(), nil)

		return
	}

	rows := make([]map[string]any, 0, len(resp.GetUsers()))

	for _, u := range resp.GetUsers() {
		if !ctx.isManager && u.GetName() != ctx.user.Name {
			continue
		}
		rows = append(rows, map[string]any{
			"name":      u.GetName(),
			"online":    u.GetOnlineNodes(),
			"nodes":     u.GetNodes(),
			"routes":    u.GetRoutes(),
			"derp_sent": u.GetDerpSent(),
			"derp_recv": u.GetDerpRecv(),
		})
	}

	sort.SliceStable(rows, func(i, j int) bool {
		return rows[i]["online"].(uint64) > rows[j]["online"].(uint64)
	})

	panelTable(w, rows, len(rows))
}

// ---------------- 用户 ----------------

// PanelUsers GET /api/user/getUsers
func (h *Headscale) PanelUsers(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	users, err := h.state.ListAllUsers()
	if err != nil {
		panelRes(w, "1", err.Error(), nil)
		return
	}

	admins, _ := h.state.AllUserAdminFields()
	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search_name")))
	filterRole := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("filter_role")))
	filterStatus := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("filter_status")))
	filterExpire := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("filter_expire")))
	filterRoute := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("filter_route")))
	filterOnline := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("filter_online")))

	// 每个用户实际有多少节点、其中多少在线，用于「用户」列表的默认排序。
	nodeTotal := map[uint64]int{}
	nodeOnline := map[uint64]int{}

	if resp, nerr := newHeadscaleV1APIServer(h).ListNodes(r.Context(), &v1.ListNodesRequest{}); nerr == nil {
		for _, n := range resp.GetNodes() {
			if n.GetUser() == nil {
				continue
			}
			uid := n.GetUser().GetId()
			nodeTotal[uid]++
			if n.GetOnline() {
				nodeOnline[uid]++
			}
		}
	}

	now := time.Now()
	rows := make([]map[string]any, 0, len(users))

	for i := range users {
		u := &users[i]
		if !ctx.showUser(u.ID) {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(u.Name), search) {
			continue
		}
		a := admins[u.ID]
		role := a.Role
		expireISO := panelISOFromWall(a.Expire)
		route := panelFlag(a.Route)
		enable := panelFlag(a.Enable)
		online := nodeOnline[uint64(u.ID)]

		if filterRole != "" && strings.ToLower(role) != filterRole {
			continue
		}
		if filterOnline == "has" && online == 0 {
			continue
		}
		if filterOnline == "none" && online > 0 {
			continue
		}
		if filterStatus == "enabled" && enable != "1" {
			continue
		}
		if filterStatus == "disabled" && enable == "1" {
			continue
		}
		if filterRoute == "allowed" && route != "1" {
			continue
		}
		if filterRoute == "blocked" && route == "1" {
			continue
		}

		switch filterExpire {
		case "none":
			if expireISO != "" {
				continue
			}
		case "expired", "active":
			if expireISO == "" {
				continue
			}

			t, err := time.Parse(time.RFC3339, expireISO)
			if err != nil {
				continue
			}

			expired := t.Before(now)
			if (filterExpire == "expired") != expired {
				continue
			}
		}

		rows = append(rows, map[string]any{
			"id":         u.ID,
			"userName":   u.Name,
			"createTime": u.CreatedAt.Local().Format("2006-01-02 15:04:05"),
			"cellphone":  a.Cellphone,
			"email":      u.Email,
			"role":       role,
			"expire":     trimZone(a.Expire),
			"expire_iso": expireISO,
			"node":       a.Node,
			"online":     online,
			"nodes":      nodeTotal[uint64(u.ID)],
			"route":      route,
			"enable":     enable,
		})
	}

	sortKey, order := panelSortParams(r)
	if order == "" {
		// 默认：在线节点最多的用户在前，其次节点总数，最后按 id。
		sort.SliceStable(rows, func(i, j int) bool {
			ai, _ := rows[i]["online"].(int)
			aj, _ := rows[j]["online"].(int)
			if ai != aj {
				return ai > aj
			}

			ni, _ := rows[i]["nodes"].(int)
			nj, _ := rows[j]["nodes"].(int)
			if ni != nj {
				return ni > nj
			}

			return rows[i]["id"].(uint) < rows[j]["id"].(uint)
		})
	} else if sortKey == "expire" {
		// 未设置到期时间的用户排在最后，而不是空串跑到最前面。
		for _, row := range rows {
			if strings.TrimSpace(fmt.Sprint(row["expire"])) == "" {
				row["expire_rank"] = "9999-12-31 23:59:59"
			} else {
				row["expire_rank"] = row["expire"]
			}
		}

		panelSortRows(rows, "expire_rank", order)
	} else {
		panelSortRows(rows, sortKey, order)
	}

	_, limit, offset := panelPage(r)
	total := len(rows)

	panelTable(w, panelPageSlice(rows, limit, offset), total)
}

// PanelUserReExpire POST /api/user/re_expire
func (h *Headscale) PanelUserReExpire(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	if !panelRequireManager(w, ctx) {
		return
	}

	_ = r.ParseForm()

	var id uint64

	fmt.Sscanf(r.FormValue("user_id"), "%d", &id)

	val := strings.TrimSpace(r.FormValue("new_expire"))
	if val != "" {
		if _, err := time.ParseInLocation("2006-01-02 15:04:05", val, time.Local); err != nil {
			panelRes(w, "1", "到期时间格式不正确，应为 YYYY-MM-DD HH:MM:SS", nil)

			return
		}
	}

	if err := h.state.UpdateUserAdminColumns(types.UserID(id), map[string]string{"expire": val}); err != nil {
		panelRes(w, "1", err.Error(), nil)

		return
	}

	expireText := val
	if expireText == "" {
		expireText = "不设置"
	}
	h.panelLog(ctx, r, "user.expire", h.panelUserName(id), fmt.Sprintf("修改用户到期时间：%s -> %s", h.panelUserName(id), expireText))
	panelRes(w, "0", "更新成功", "")
}

// PanelUserReNode POST /api/user/re_node
func (h *Headscale) PanelUserReNode(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	if !panelRequireManager(w, ctx) {
		return
	}

	_ = r.ParseForm()

	var id uint64

	fmt.Sscanf(r.FormValue("user_id"), "%d", &id)

	if err := h.state.UpdateUserAdminColumns(types.UserID(id), map[string]string{"node": strings.TrimSpace(r.FormValue("new_node"))}); err != nil {
		panelRes(w, "1", err.Error(), nil)

		return
	}

	h.panelLog(ctx, r, "user.node_limit", h.panelUserName(id), fmt.Sprintf("修改用户节点限制：%s -> %s", h.panelUserName(id), strings.TrimSpace(r.FormValue("new_node"))))
	panelRes(w, "0", "更新成功", "")
}

// PanelUserDelete POST /api/user/delUser
func (h *Headscale) PanelUserDelete(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	if !panelRequireManager(w, ctx) {
		return
	}

	_ = r.ParseForm()

	var id uint64

	fmt.Sscanf(r.FormValue("user_id"), "%d", &id)

	u, err := h.state.GetUserByID(types.UserID(id))
	if err == nil && u.Name == "admin" {
		panelRes(w, "1", "删除失败，无法删除admin用户", nil)

		return
	}

	userName := h.panelUserName(id)

	if _, err := newHeadscaleV1APIServer(h).DeleteUser(r.Context(), &v1.DeleteUserRequest{Id: id}); err != nil {
		if strings.Contains(err.Error(), "user not empty") {
			panelRes(w, "2", "该用户存在节点未删除", nil)

			return
		}
		panelRes(w, "1", "删除失败："+err.Error(), nil)

		return
	}

	h.panelLog(ctx, r, "user.delete", userName, "删除用户："+userName)
	panelRes(w, "0", "删除成功", "")
}

// PanelUserEnable POST /api/user/user_enable
func (h *Headscale) PanelUserEnable(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	if !panelRequireManager(w, ctx) {
		return
	}

	_ = r.ParseForm()

	var id uint64

	fmt.Sscanf(r.FormValue("user_id"), "%d", &id)

	enable := r.FormValue("enable") == "true"
	if !enable {
		if u, err := h.state.GetUserByID(types.UserID(id)); err == nil && u.Name == "admin" {
			panelRes(w, "1", "停用失败，无法停用admin用户", nil)

			return
		}
	}

	msg := "停用成功"
	if enable {
		msg = "启用成功"
	}

	val := "0"
	if enable {
		val = "1"
	}

	if err := h.state.UpdateUserAdminColumns(types.UserID(id), map[string]string{"enable": val}); err != nil {
		panelRes(w, "1", err.Error(), nil)

		return
	}

	if enable {
		h.panelLog(ctx, r, "user.enable", h.panelUserName(id), "启用用户："+h.panelUserName(id))
	} else {
		h.panelLog(ctx, r, "user.disable", h.panelUserName(id), "停用用户："+h.panelUserName(id))
	}
	panelRes(w, "0", msg, "")
}

// PanelUserRouteEnable POST /api/user/route_enable
func (h *Headscale) PanelUserRouteEnable(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	if !panelRequireManager(w, ctx) {
		return
	}

	_ = r.ParseForm()

	var id uint64

	fmt.Sscanf(r.FormValue("user_id"), "%d", &id)

	val := "0"

	msg := "停用成功"

	if r.FormValue("enable") == "true" {
		val = "1"
		msg = "启用成功"
	}

	if err := h.state.UpdateUserAdminColumns(types.UserID(id), map[string]string{"route": val}); err != nil {
		panelRes(w, "1", err.Error(), nil)

		return
	}

	routeText := "关闭"
	if val == "1" {
		routeText = "开启"
	}
	h.panelLog(ctx, r, "user.route", h.panelUserName(id), fmt.Sprintf("修改用户路由权限：%s -> %s", h.panelUserName(id), routeText))
	panelRes(w, "0", msg, "")
}

// PanelUserMode POST /api/set/user_mode
func (h *Headscale) PanelUserMode(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	if ctx.admin.Role != "manager" {
		panelRes(w, "1", "需要管理员权限", nil)

		return
	}

	_ = r.ParseForm()

	mode := r.FormValue("mode")
	if mode != "user" {
		mode = "admin"
	}

	h.setWebSessionMode(w, r, ctx.user.ID, mode)

	label := "管理员"
	if mode == "user" {
		label = "用户"
	}

	panelRes(w, "0", "已切换到"+label+"模式", "")
}

// ---------------- 路由 ----------------

// PanelRoutes GET /api/route/getAllRoutes
func (h *Headscale) PanelRoutes(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search_name")))
	rows := make([]map[string]any, 0)

	for _, n := range nodesToProto(h.state, h.state.ListNodes()) {
		userName := "-"
		if n.GetUser() != nil {
			userName = n.GetUser().GetName()
			if !ctx.showUser(uint(n.GetUser().GetId())) {
				continue
			}
		} else if !ctx.isManager {
			continue
		}

		if search != "" && !strings.Contains(strings.ToLower(userName), search) {
			continue
		}

		nodeName := n.GetGivenName()
		if nodeName == "" {
			nodeName = n.GetName()
		}

		approved := map[string]bool{}
		for _, route := range n.GetApprovedRoutes() {
			approved[route] = true
		}

		var exitRoutes, otherRoutes []string

		for _, route := range n.GetAvailableRoutes() {
			if route == "0.0.0.0/0" || route == "::/0" {
				exitRoutes = append(exitRoutes, route)
			} else {
				otherRoutes = append(otherRoutes, route)
			}
		}

		if len(exitRoutes) > 0 {
			both := containsString(exitRoutes, "0.0.0.0/0") && containsString(exitRoutes, "::/0")
			label := exitRoutes[0]
			if both {
				label = "0.0.0.0/0,::/0"
			}

			enabled := true
			for _, route := range exitRoutes {
				if !approved[route] {
					enabled = false
				}
			}

			rows = append(rows, map[string]any{
				"id": len(rows) + 1, "nodeId": n.GetId(), "userName": userName,
				"nodeName": nodeName, "route": label, "enabled": enabled,
			})
		}

		for _, route := range otherRoutes {
			rows = append(rows, map[string]any{
				"id": len(rows) + 1, "nodeId": n.GetId(), "userName": userName,
				"nodeName": nodeName, "route": route, "enabled": approved[route],
			})
		}
	}

	// 路由的默认顺序沿用节点和通告顺序；只有用户点列头时才重排。
	if sortKey, order := panelSortParams(r); order != "" {
		panelSortRows(rows, sortKey, order)
	}

	limit, offset := panelOptionalPage(r)
	total := len(rows)

	panelTable(w, panelPageSlice(rows, limit, offset), total)
}

// PanelRouteToggle POST /api/route/toggleRoute
func (h *Headscale) PanelRouteToggle(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	_ = r.ParseForm()

	var id uint64

	fmt.Sscanf(r.FormValue("nodeId"), "%d", &id)

	routeCIDR := strings.TrimSpace(r.FormValue("route"))
	enable := r.FormValue("enable") != "0"

	if id == 0 || routeCIDR == "" {
		panelRes(w, "1", "缺少参数", nil)
		return
	}

	node, ok := h.state.GetNodeByID(types.NodeID(id))
	if !ok {
		panelRes(w, "1", "节点不存在", nil)
		return
	}
	if !ctx.showUser(node.UserID().Get()) {
		panelRes(w, "1", "非法请求", nil)

		return
	}

	// users.route 开关管的是「谁能审批路由」，管理员也不例外。
	if ctx.admin.Route != "1" {
		if ctx.admin.Role == "manager" {
			panelRes(w, "1", "你当前无此权限，请在「用户管理」里为自己打开「路由」开关", nil)
		} else {
			panelRes(w, "1", "你当前无此权限！请联系管理员", nil)
		}

		return
	}

	toggle := []string{routeCIDR}
	if routeCIDR == "0.0.0.0/0,::/0" {
		toggle = []string{"0.0.0.0/0", "::/0"}
	}

	current := node.Proto().GetApprovedRoutes()
	next := make([]string, 0, len(current)+len(toggle))

	if enable {
		next = append(next, current...)

		for _, route := range toggle {
			if !containsString(next, route) {
				next = append(next, route)
			}
		}
	} else {
		for _, route := range current {
			if !containsString(toggle, route) {
				next = append(next, route)
			}
		}
	}

	if _, err := newHeadscaleV1APIServer(h).SetApprovedRoutes(r.Context(), &v1.SetApprovedRoutesRequest{
		NodeId: id, Routes: next,
	}); err != nil {
		panelRes(w, "1", err.Error(), nil)

		return
	}

	status := "停用"
	if enable {
		status = "启用"
	}

	routeAction := "route.enable"
	if !enable {
		routeAction = "route.disable"
	}
	h.panelLog(ctx, r, routeAction, routeCIDR, status+"路由："+routeCIDR)
	panelRes(w, "0", "路由"+status+"成功", "")
}

// ---------------- ACL ----------------

// PanelACLGet GET/POST /api/acl/get_acl —— 前端用的是 $.post。
func (h *Headscale) PanelACLGet(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	if !panelRequireManager(w, ctx) {
		return
	}

	resp, err := newHeadscaleV1APIServer(h).GetPolicy(r.Context(), &v1.GetPolicyRequest{})
	if err != nil {
		panelRes(w, "1", err.Error(), nil)

		return
	}

	panelRes(w, "0", "ok", resp.GetPolicy())
}

// PanelACLSave POST /api/acl/save_acl
func (h *Headscale) PanelACLSave(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	if !panelRequireManager(w, ctx) {
		return
	}

	_ = r.ParseForm()

	if _, err := newHeadscaleV1APIServer(h).SetPolicy(r.Context(), &v1.SetPolicyRequest{Policy: r.FormValue("acl")}); err != nil {
		panelRes(w, "1", err.Error(), nil)

		return
	}

	h.panelLog(ctx, r, "acl.save", "ACL", "保存 ACL 策略")
	panelRes(w, "0", "ACL 已保存并生效", nil)
}

// PanelACLReload POST /api/acl/reload —— 策略在 headscale 里是热生效的，保存即重载。
func (h *Headscale) PanelACLReload(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	if !panelRequireManager(w, ctx) {
		return
	}

	panelRes(w, "0", "已生效", nil)
}

// ---------------- 预授权密钥 ----------------

// PanelPreAuthKeys GET /api/preauthkey/getPreAuthKey
func (h *Headscale) PanelPreAuthKeys(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	resp, err := newHeadscaleV1APIServer(h).ListPreAuthKeys(r.Context(), &v1.ListPreAuthKeysRequest{})
	if err != nil {
		panelRes(w, "1", err.Error(), nil)
		return
	}

	rows := make([]map[string]any, 0, len(resp.GetPreAuthKeys()))
	q := r.URL.Query()
	nowUnix := time.Now().Unix()

	for _, k := range resp.GetPreAuthKeys() {
		// tagged key 的 user 为空，原面板只给管理员看
		if k.GetUser() == nil {
			continue
		}
		if !ctx.showUser(uint(k.GetUser().GetId())) {
			continue
		}
		if search := strings.ToLower(strings.TrimSpace(q.Get("search_name"))); search != "" &&
			!strings.Contains(strings.ToLower(k.GetUser().GetName()), search) {
			continue
		}

		expUnix := int64(0)
		if k.GetExpiration() != nil {
			expUnix = k.GetExpiration().AsTime().Unix()
		}

		switch q.Get("filter_expire") {
		case "active":
			if expUnix != 0 && expUnix <= nowUnix {
				continue
			}
		case "expired":
			if expUnix == 0 || expUnix > nowUnix {
				continue
			}
		case "none":
			if expUnix != 0 {
				continue
			}
		}

		switch q.Get("filter_reusable") {
		case "yes":
			if !k.GetReusable() {
				continue
			}
		case "no":
			if k.GetReusable() {
				continue
			}
		}

		switch q.Get("filter_ephemeral") {
		case "yes":
			if !k.GetEphemeral() {
				continue
			}
		case "no":
			if k.GetEphemeral() {
				continue
			}
		}

		rows = append(rows, map[string]any{
			"id":          k.GetId(),
			"key":         k.GetKey(),
			"name":        k.GetUser().GetName(),
			"userName":    k.GetUser().GetName(),
			"reusable":    k.GetReusable(),
			"ephemeral":   k.GetEphemeral(),
			"used":        k.GetUsed(),
			"expiration":  panelTS(k.GetExpiration()),
			"create_time": panelTS(k.GetCreatedAt()),
			"_expUnix":    expUnix,
		})
	}

	// 到期时间分组：0=未过期，1=永不过期，2=已过期。
	// 默认把有效的排前面；有效组内越快到期越靠前，已过期组内最近过期的靠前。
	keyRank := func(row map[string]any) int {
		exp, _ := row["_expUnix"].(int64)
		switch {
		case exp == 0:
			return 1
		case exp > nowUnix:
			return 0
		default:
			return 2
		}
	}
	keyExp := func(row map[string]any) int64 {
		exp, _ := row["_expUnix"].(int64)

		return exp
	}

	sortKey, order := panelSortParams(r)
	switch {
	case sortKey == "expiration" && order != "":
		desc := order == "desc"

		sort.SliceStable(rows, func(i, j int) bool {
			ri, rj := keyRank(rows[i]), keyRank(rows[j])
			if ri != rj {
				return ri < rj
			}
			ei, ej := keyExp(rows[i]), keyExp(rows[j])
			if desc {
				return ei > ej
			}

			return ei < ej
		})
	case order != "":
		panelSortRows(rows, sortKey, order)
	default:
		sort.SliceStable(rows, func(i, j int) bool {
			ri, rj := keyRank(rows[i]), keyRank(rows[j])
			if ri != rj {
				return ri < rj
			}
			switch ri {
			case 1:
				return rows[i]["id"].(uint64) > rows[j]["id"].(uint64)
			case 2:
				return keyExp(rows[i]) > keyExp(rows[j])
			default:
				return keyExp(rows[i]) < keyExp(rows[j])
			}
		})
	}

	for _, row := range rows {
		delete(row, "_expUnix")
	}

	limit, offset := panelOptionalPage(r)
	total := len(rows)

	panelTable(w, panelPageSlice(rows, limit, offset), total)
}

// PanelPreAuthKeyAdd POST /api/preauthkey/addKey
func (h *Headscale) PanelPreAuthKeyAdd(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	_ = r.ParseForm()

	days, err := strconv.Atoi(strings.TrimSpace(r.FormValue("expireDays")))
	if err != nil || days <= 0 {
		days = 7
	}

	var exp *timestamppb.Timestamp

	exp = timestamppb.New(time.Now().Add(time.Duration(days) * 24 * time.Hour))

	resp, err := newHeadscaleV1APIServer(h).CreatePreAuthKey(r.Context(), &v1.CreatePreAuthKeyRequest{
		User:       uint64(ctx.user.ID),
		Reusable:   r.FormValue("reusable") == "true" || r.FormValue("reusable") == "on",
		Ephemeral:  r.FormValue("ephemeral") == "true" || r.FormValue("ephemeral") == "on",
		Expiration: exp,
	})
	if err != nil {
		panelRes(w, "1", err.Error(), nil)

		return
	}

	// 页面会 JSON.parse(res.data) 取 preAuthKey.key
	data, _ := json.Marshal(map[string]any{
		"preAuthKey": map[string]any{"key": resp.GetPreAuthKey().GetKey()},
	})

	keyTarget := fmt.Sprintf("ID:%d", resp.GetPreAuthKey().GetId())
	h.panelLog(ctx, r, "key.create", keyTarget, fmt.Sprintf("创建预授权密钥：%s，有效期 %d 天", ctx.user.Name, days))
	panelRes(w, "0", "获取成功", string(data))
}

// PanelPreAuthKeyDel POST /api/preauthkey/delKey
func (h *Headscale) PanelPreAuthKeyDel(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	_ = r.ParseForm()

	var id uint64

	fmt.Sscanf(r.FormValue("keyId"), "%d", &id)

	if _, err := newHeadscaleV1APIServer(h).DeletePreAuthKey(r.Context(), &v1.DeletePreAuthKeyRequest{Id: id}); err != nil {
		panelRes(w, "1", "删除失败："+err.Error(), nil)

		return
	}

	h.panelLog(ctx, r, "key.delete", fmt.Sprintf("ID:%d", id), fmt.Sprintf("删除预授权密钥：ID %d", id))
	_ = ctx
	panelRes(w, "0", "删除成功", "")
}

// ---------------- 日志 ----------------

// PanelLogs GET /api/log/getLogs
func (h *Headscale) PanelLogs(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	_, limit, offset := panelPage(r)

	only := types.UserID(0)
	if !ctx.isManager {
		only = types.UserID(ctx.user.ID)
	}

	search := strings.TrimSpace(r.URL.Query().Get("search_name"))

	rows, total, err := h.state.ListLogs(limit, offset, only, search)
	if err != nil {
		panelRes(w, "1", err.Error(), nil)
		return
	}

	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		name := fmt.Sprint(row["user"])
		out = append(out, map[string]any{
			"id":          row["id"],
			"name":        name,
			"content":     row["content"],
			"create_time": trimZone(fmt.Sprint(row["created_at"])),
			"action":      fmt.Sprint(row["action"]),
			"target":      fmt.Sprint(row["target"]),
			"ip":          fmt.Sprint(row["ip"]),
			"result":      fmt.Sprint(row["result"]),
		})
	}

	panelTable(w, out, int(total))
}

// ---------------- 系统 ----------------

// PanelSystemInfo GET /api/system/info
func (h *Headscale) PanelSystemInfo(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.panelCtx(r); !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	var memTotal, memAvail uint64

	if b, err := os.ReadFile("/proc/meminfo"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			var key string

			var val uint64

			if _, err := fmt.Sscanf(line, "%s %d", &key, &val); err != nil {
				continue
			}

			switch key {
			case "MemTotal:":
				memTotal = val * 1024
			case "MemAvailable:":
				memAvail = val * 1024
			}
		}
	}

	memPct := 0.0
	if memTotal > 0 {
		memPct = float64(memTotal-memAvail) / float64(memTotal) * 100
	}

	// 负载当 CPU 使用率的近似
	cpuPct := 0.0

	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		var l1 float64
		if _, err := fmt.Sscanf(string(b), "%f", &l1); err == nil {
			cpuPct = l1 * 100 / float64(maxInt(1, runtimeNumCPU()))
			if cpuPct > 100 {
				cpuPct = 100
			}
		}
	}

	webJSON(w, http.StatusOK, map[string]any{
		"cpu_usage":            cpuPct,
		"memory_usage_percent": memPct,
		"sent_speed":           0,
		"recv_speed":           0,
		"headscale_version":    types.GetVersionInfo().Version,
		"runtime_env":          panelRuntimeEnv(),
	})
}

// panelRuntimeEnv 描述面板进程的运行环境，例如 "Docker · Debian 12 · amd64"。
func panelRuntimeEnv() string {
	kind := "宿主机"
	if panelInContainer() {
		kind = "Docker"
	}

	distro := panelDistroName()
	if distro == "" {
		distro = runtime.GOOS
	}

	return kind + " · " + distro + " · " + runtime.GOARCH
}

// panelInContainer 用容器的两个常见标记判断：/.dockerenv 和 1 号进程的 cgroup。
func panelInContainer() bool {
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return true
	}

	b, err := os.ReadFile("/proc/1/cgroup")
	if err != nil {
		return false
	}

	cg := string(b)

	return strings.Contains(cg, "docker") ||
		strings.Contains(cg, "kubepods") ||
		strings.Contains(cg, "containerd")
}

// panelDistroName 取 os-release 里的 NAME + VERSION_ID，拿不到就返回空。
func panelDistroName() string {
	b, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return ""
	}

	var name, version string

	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}

		v = strings.Trim(strings.TrimSpace(v), `"`)

		switch k {
		case "NAME":
			name = v
		case "VERSION_ID":
			version = v
		}
	}

	if name == "" {
		return ""
	}

	if version != "" {
		name += " " + version
	}

	return name
}

func trimZone(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}

	// RFC3339（带 Z 或偏移）统一转成本地墙钟
	if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
		return t.Local().Format("2006-01-02 15:04:05")
	}

	// 裸墙钟：去掉偏移和秒后的小数
	if i := strings.IndexAny(v, "+Z"); i > 0 {
		v = v[:i]
	}
	if i := strings.Index(v, "."); i > 0 {
		v = v[:i]
	}

	return strings.TrimSpace(v)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}

	return b
}

func runtimeNumCPU() int {
	// 读 /proc/cpuinfo 行数，和宿主机看到的逻辑核保持一致
	b, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return 1
	}

	n := strings.Count(string(b), "processor")
	if n < 1 {
		n = 1
	}

	return n
}

type panelHistoryPoint struct {
	TS   int64  `json:"ts"`
	Sent uint64 `json:"sent"`
	Recv uint64 `json:"recv"`
}

// PanelDataUsage GET /api/system/data_usage：转成面板图表要的 24 个字母键。
func (h *Headscale) PanelDataUsage(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.panelCtx(r); !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	var points []panelHistoryPoint

	if f, err := os.Open(derpHistoryPath); err == nil {
		sc := json.NewDecoder(f)
		for {
			var p panelHistoryPoint
			if err := sc.Decode(&p); err != nil {
				break
			}
			points = append(points, p)
		}
		_ = f.Close()
	}

	// 24 小时，每小时一个桶；取桶内平均速率（B/s）
	now := time.Now()
	hour := int64(3600)
	buckets := make(map[int64][2]float64)
	counts := make(map[int64]int)

	for i := 1; i < len(points); i++ {
		dt := points[i].TS - points[i-1].TS
		if dt <= 0 {
			continue
		}

		b := points[i].TS / hour * hour

		var ds, dr uint64

		if points[i].Sent > points[i-1].Sent {
			ds = points[i].Sent - points[i-1].Sent
		}
		if points[i].Recv > points[i-1].Recv {
			dr = points[i].Recv - points[i-1].Recv
		}

		cell := buckets[b]
		cell[0] += float64(ds) / float64(dt)
		cell[1] += float64(dr) / float64(dt)
		buckets[b] = cell
		counts[b]++
	}

	keys := "abcdefghijklmnopqrstuvwxy"
	sent := map[string]int64{}
	recv := map[string]int64{}

	for i := 23; i >= 0; i-- {
		hh := now.Add(-time.Duration(i) * time.Hour)
		b := hh.Unix() / hour * hour
		idx := 23 - i
		if idx >= len(keys) {
			break
		}

		k := string(keys[idx])
		cell := buckets[b]
		c := counts[b]

		if c > 0 {
			sent[k] = int64(cell[0] / float64(c))
			recv[k] = int64(cell[1] / float64(c))
		} else {
			sent[k] = 0
			recv[k] = 0
		}
	}

	webJSON(w, http.StatusOK, map[string]any{"sent": sent, "recv": recv})
}

// ---------------- headscale 进程 ----------------

// PanelHeadscaleStatus GET /api/set/headscale_status
//
// headscale 就在当前进程里：能回这句话就是运行中。
func (h *Headscale) PanelHeadscaleStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.panelCtx(r); !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	panelRes(w, "0", "运行中", map[string]any{"running": true})
}

// PanelRestartHeadscale POST /api/set/restart_headscale
//
// 重启自己：先回响应，再由一个脱离的 shell 在 2 秒后 exec 新的 headscale。
// 用 `headscale serve` 这两个参数启动，是因为面板 utils 里的进程识别是按
// argv 精确匹配 ['headscale','serve'] 的。
func (h *Headscale) PanelRestartHeadscale(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	if !panelRequireManager(w, ctx) {
		return
	}

	h.panelLog(ctx, r, "headscale.restart", "headscale", "重启 headscale")
	panelRes(w, "0", "正在重启 headscale，稍等几秒后刷新页面", nil)

	go func() {
		time.Sleep(300 * time.Millisecond)

		logPath := "/var/lib/headscale/headscale.log"
		cmd := exec.Command("sh", "-c",
			"sleep 2; exec headscale serve >> "+logPath+" 2>&1")
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

		if err := cmd.Start(); err != nil {
			log.Error().Err(err).Msg("restart headscale: start helper failed")

			return
		}

		log.Info().Msg("restart headscale: exiting for supervisor restart")
		os.Exit(0)
	}()
}

// ---------------- headscale 日志 ----------------

const panelLogNoise = "Health check"

func panelLogLineNoise(line string) bool {
	return strings.Contains(line, "Health check") || strings.Contains(line, "Monitoring log")
}

func panelTailLines(path string, want, skip int) ([]string, bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()

	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, false, err
	}

	// 从末尾按 256KB/1MB/4MB 往回读，凑够 want+skip 行就停
	kept := []string{}
	start := int64(0)

	for _, limit := range []int64{256 << 10, 1 << 20, 4 << 20} {
		start = size - limit
		if start < 0 {
			start = 0
		}
		if _, err := f.Seek(start, io.SeekStart); err != nil {
			return nil, false, err
		}

		raw, err := io.ReadAll(f)
		if err != nil {
			return nil, false, err
		}

		lines := strings.Split(string(raw), "\n")
		if start > 0 && len(lines) > 0 {
			lines = lines[1:] // 从中间切进去，头一段是半行
		}

		kept = kept[:0]
		for _, line := range lines {
			if line != "" && !panelLogLineNoise(line) {
				kept = append(kept, line)
			}
		}

		if len(kept) >= want+skip || start == 0 {
			break
		}
	}

	end := len(kept) - skip
	if end < 0 {
		end = 0
	}

	begin := end - want
	if begin < 0 {
		begin = 0
	}

	page := kept[begin:end]
	more := (begin > 0 || start > 0) && len(page) > 0

	return page, more, nil
}

func panelHeadLines(path string, want, skip int) ([]string, bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()

	kept := []string{}

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), 4<<20)

	for sc.Scan() {
		line := sc.Text()
		if line == "" || panelLogLineNoise(line) {
			continue
		}
		kept = append(kept, line)

		if len(kept) > skip+want {
			break
		}
	}

	if err := sc.Err(); err != nil {
		return nil, false, err
	}

	end := skip + want
	if end > len(kept) {
		end = len(kept)
	}
	begin := skip
	if begin > end {
		begin = end
	}

	return kept[begin:end], len(kept) > skip+want, nil
}

func panelCountLines(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	total := 0

	buf := make([]byte, 4<<20)

	for {
		n, err := f.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			total += strings.Count(string(chunk), "\n")
			total -= strings.Count(string(chunk), "Health check")
			total -= strings.Count(string(chunk), "Monitoring log")
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, err
		}
	}

	if total < 0 {
		total = 0
	}

	return total, nil
}

// PanelHeadscaleLog GET /api/set/headscale_log
func (h *Headscale) PanelHeadscaleLog(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	if !panelRequireManager(w, ctx) {
		return
	}

	q := r.URL.Query()

	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}

	size, _ := strconv.Atoi(q.Get("size"))
	if size <= 0 {
		size = 100
	}
	if size > 500 {
		size = 500
	}

	path := "/var/lib/headscale/headscale.log"
	skip := (page - 1) * size

	var (
		lines []string
		more  bool
		err   error
	)

	hasOlder, hasNewer := false, false

	if q.Get("pos") == "head" {
		lines, more, err = panelHeadLines(path, size, skip)
		hasOlder, hasNewer = page > 1, more
	} else {
		lines, more, err = panelTailLines(path, size, skip)
		hasOlder, hasNewer = more, page > 1
	}

	if err != nil {
		if os.IsNotExist(err) {
			panelRes(w, "1", "日志文件不存在", "")

			return
		}
		panelRes(w, "1", "读取失败: "+err.Error(), "")

		return
	}

	var sb strings.Builder
	for _, line := range lines {
		sb.WriteString(line)
		sb.WriteString("\n")
	}

	data := map[string]any{
		"lines":     sb.String(),
		"page":      page,
		"size":      size,
		"has_older": hasOlder,
		"has_newer": hasNewer,
	}

	if q.Get("total") != "" {
		total, err := panelCountLines(path)
		if err == nil {
			pages := (total + size - 1) / size
			if pages < 1 {
				pages = 1
			}
			data["total_pages"] = pages
		}
	}

	panelRes(w, "0", "ok", data)
}

// ---------------- 改密码 ----------------

// PanelPassword POST /password
func (h *Headscale) PanelPassword(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	_ = r.ParseForm()

	old := r.FormValue("password")
	// 表单里 confirmPassword 是「新密码」，new_password 是「确认新密码」
	newPass := r.FormValue("confirmPassword")
	confirm := r.FormValue("new_password")

	if !checkWerkzeugPassword(ctx.admin.Password, old) {
		panelRes(w, "1", "当前密码不正确", "")

		return
	}

	if newPass != confirm {
		panelRes(w, "1", "两次输入的新密码不一致", "")

		return
	}

	if len(newPass) < 6 || len(newPass) > 16 {
		panelRes(w, "1", "新密码长度需为 6 到 16 个字符", "")

		return
	}

	hashed, err := werkzeugScryptHash(newPass)
	if err != nil {
		panelRes(w, "1", "加密失败", "")

		return
	}

	if err := h.state.UpdateUserAdminColumns(types.UserID(ctx.user.ID), map[string]string{"password": hashed}); err != nil {
		panelRes(w, "1", err.Error(), "")

		return
	}

	h.panelLog(ctx, r, "password.change", ctx.user.Name, "修改密码")

	// 原面板改完密码会退出登录
	http.SetCookie(w, &http.Cookie{Name: webCookieName, Value: "", Path: "/", MaxAge: -1})
	panelRes(w, "0", "修改成功", "")
}

// werkzeugScryptHash 生成 Werkzeug 兼容的 scrypt 哈希：
// scrypt:32768:8:1$<salt>$<hex>
func werkzeugScryptHash(password string) (string, error) {
	const (
		n      = 32768
		r      = 8
		p      = 1
		keyLen = 64
	)

	saltBytes := make([]byte, 12)
	if _, err := rand.Read(saltBytes); err != nil {
		return "", err
	}

	salt := hex.EncodeToString(saltBytes)

	key, err := scrypt.Key([]byte(password), []byte(salt), n, r, p, keyLen)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("scrypt:%d:%d:%d$%s$%s", n, r, p, salt, hex.EncodeToString(key)), nil
}

// ---------------- 设置 ----------------

// 面板自己的设置，和 headscale 的 config.yaml 分开存储：headscale 的代码不读
// 这个文件，只有面板的设置页、注册和发信逻辑会用到。
var panelSettingsPath = "/var/lib/headscale/panel_settings.yaml"

var panelSettingsKeys = []string{
	"SERVER_URL",
	"DEFAULT_NODE_COUNT", "OPEN_USER_REG", "DEFAULT_REG_DAYS",
	"SMTP_HOST", "SMTP_PORT", "SMTP_USER", "SMTP_PASSWORD", "SMTP_FROM",
	"SMTP_FROM_NAME", "SMTP_SSL", "EMAIL_VERIFY_REG", "IP_LOG_ENABLED",
	"MONITOR_IFACE",
}

// 日志里用的中文名；没列到的键原样输出。
var panelSettingLabels = map[string]string{
	"SERVER_URL":         "服务地址",
	"DEFAULT_NODE_COUNT": "默认节点限制",
	"OPEN_USER_REG":      "对外注册",
	"DEFAULT_REG_DAYS":   "新用户默认天数",
	"SMTP_HOST":          "SMTP 服务器",
	"SMTP_PORT":          "SMTP 端口",
	"SMTP_USER":          "SMTP 登录用户",
	"SMTP_PASSWORD":      "SMTP 授权码",
	"SMTP_FROM":          "发件邮箱",
	"SMTP_FROM_NAME":     "发件昵称",
	"SMTP_SSL":           "SMTP 加密方式",
	"EMAIL_VERIFY_REG":   "邮箱验证注册",
	"IP_LOG_ENABLED":     "记录登录 IP",
	"MONITOR_IFACE":      "流量网卡",
}

func panelSettingLabel(key string) string {
	if v, ok := panelSettingLabels[key]; ok {
		return v
	}

	return key
}

func readPanelSettings() map[string]string {
	out := map[string]string{}

	b, err := os.ReadFile(panelSettingsPath)
	if err != nil {
		return out
	}

	_ = yaml.Unmarshal(b, &out)

	return out
}

const panelSettingsHeader = "# 面板设置，headscale 不读取；由「设置」页自动保存。\n"

func writePanelSettings(settings map[string]string) error {
	b, err := yaml.Marshal(settings)
	if err != nil {
		return err
	}

	return os.WriteFile(panelSettingsPath, append([]byte(panelSettingsHeader), b...), 0o600)
}

// panelSettingsDefaults 是全新安装的出厂值。open_user_reg 必须为 on，否则
// WebReg 会把所有注册都拒掉，连第一个 admin 都建不出来。
func panelSettingsDefaults() map[string]string {
	return map[string]string{
		"DEFAULT_NODE_COUNT": "3",
		"DEFAULT_REG_DAYS":   "7",
		"EMAIL_VERIFY_REG":   "off",
		"IP_LOG_ENABLED":     "on",
		"MONITOR_IFACE":      "",
		"OPEN_USER_REG":      "on",
	}
}

// ensurePanelSettings 保证面板设置文件存在。已有文件不动；没有就写默认值。
// 从 v5.7 升级时 config.yaml 里的旧面板键不再读取，设置会回到默认值，
// 由用户在「设置」页重新配置。
func ensurePanelSettings() error {
	if _, err := os.Stat(panelSettingsPath); err == nil {
		return nil
	}

	if err := writePanelSettings(panelSettingsDefaults()); err != nil {
		return err
	}

	log.Info().Str("path", panelSettingsPath).Msg("created default panel settings")

	return nil
}

// PanelSettings GET /api/set/settings —— 给设置页填充当前值。
func (h *Headscale) PanelSettings(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	if !panelRequireManager(w, ctx) {
		return
	}

	settings := readPanelSettings()

	// 服务地址保存到 config.yaml，但当前进程仍在用启动时加载的值。
	// 设置页显示文件里的值（保存后刷新不会变回去），另外告诉前端是否
	// 还没重启生效。
	runningServerURL := h.cfg.ServerURL
	savedServerURL := strings.TrimSpace(panelConfigScalars()["server_url"])
	if savedServerURL == "" {
		savedServerURL = runningServerURL
	}

	data := map[string]any{
		"serverUrl":        savedServerURL,
		"serverUrlPending": savedServerURL != runningServerURL,
		"defaultRegDays":   settings["DEFAULT_REG_DAYS"],
		"defaultNodeCount": settings["DEFAULT_NODE_COUNT"],
		"openUserReg":      settings["OPEN_USER_REG"] == "on",
		"userMode":         ctx.userMode,
		"ipLogEnabled":     panelIPLogEnabled(),
		"monitorIface":     settings["MONITOR_IFACE"],
		"netInterfaces":    panelNetInterfaces(),
		"emailVerifyReg":   settings["EMAIL_VERIFY_REG"] == "on",
		"smtpHost":         settings["SMTP_HOST"],
		"smtpPort":         settings["SMTP_PORT"],
		"smtpUser":         settings["SMTP_USER"],
		"smtpPassword":     settings["SMTP_PASSWORD"],
		"smtpFrom":         settings["SMTP_FROM"],
		"smtpFromName":     settings["SMTP_FROM_NAME"],
		"smtpSsl":          settings["SMTP_SSL"] != "off",
		"magicDns":         h.cfg.DNSConfig.MagicDNS,
		"baseDomain":       h.cfg.DNSConfig.BaseDomain,
		"nameservers":      h.cfg.DNSConfig.Nameservers.Global,
		"searchDomains":    h.cfg.DNSConfig.SearchDomains,
	}
	panelRes(w, "0", "ok", data)
}

// PanelSetUpset POST /api/set/upset —— 单个设置项自动保存。
func (h *Headscale) PanelSetUpset(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	if !panelRequireManager(w, ctx) {
		return
	}

	_ = r.ParseForm()

	settings := readPanelSettings()
	cfgScalars := panelConfigScalars()
	changedServer := false
	logLabels := make([]string, 0, len(panelSettingsKeys))

	for _, key := range panelSettingsKeys {
		val, present := r.Form[key]
		if !present {
			continue
		}

		v := val[0]

		switch key {
		case "SERVER_URL":
			// 值没变就不写盘、不记日志（自动保存会在失焦时把字段发过来）
			if strings.TrimSpace(v) == strings.TrimSpace(cfgScalars["server_url"]) {
				continue
			}

			if err := panelSetConfigScalar("server_url", v); err != nil {
				panelRes(w, "1", "写入配置失败："+err.Error(), nil)

				return
			}

			changedServer = true
		default:
			if settings[key] == v {
				continue
			}

			settings[key] = v
		}

		logLabels = append(logLabels, panelSettingLabel(key))
	}

	if len(logLabels) == 0 {
		panelRes(w, "0", "未修改", "")

		return
	}

	if err := writePanelSettings(settings); err != nil {
		panelRes(w, "1", "保存失败："+err.Error(), nil)

		return
	}

	msg := "修改成功"
	if changedServer {
		msg = "修改成功，重启 headscale 后生效"
	}

	h.panelLog(ctx, r, "settings.update", strings.Join(logLabels, "、"), "修改系统设置："+strings.Join(logLabels, "、"))
	panelRes(w, "0", msg, "")
}

// PanelSetDNS POST /api/set/upset_dns
func (h *Headscale) PanelSetDNS(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		panelRes(w, "1", "未登录", nil)
		return
	}

	if !panelRequireManager(w, ctx) {
		return
	}

	_ = r.ParseForm()

	magicDNS := r.FormValue("magicDns") == "on"

	baseDomain := strings.TrimSuffix(strings.TrimSpace(r.FormValue("baseDomain")), ".")

	splitLines := func(raw string) []string {
		out := []string{}
		for _, line := range strings.Split(strings.ReplaceAll(raw, "\r", ""), "\n") {
			line = strings.TrimSpace(line)
			if line != "" {
				out = append(out, line)
			}
		}

		return out
	}

	nameservers := splitLines(r.FormValue("nameservers"))
	searchDomains := splitLines(r.FormValue("searchDomains"))

	if magicDNS {
		if baseDomain == "" {
			panelRes(w, "1", "开启 MagicDNS 必须填写基础域名", nil)

			return
		}
		if !panelFQDN(baseDomain) {
			panelRes(w, "1", "基础域名格式不合法："+baseDomain+"（应形如 example.com）", nil)

			return
		}
		if u, err := url.Parse(h.cfg.ServerURL); err == nil && strings.EqualFold(u.Hostname(), baseDomain) {
			panelRes(w, "1", "基础域名不能与 server_url 的域名相同（"+u.Hostname()+"），headscale 会拒绝启动", nil)

			return
		}
	}

	for _, ns := range nameservers {
		if strings.HasPrefix(ns, "https://") {
			continue
		}
		if !panelIsIP(ns) {
			panelRes(w, "1", "DNS 服务器既不是 IP 也不是 https:// 地址："+ns, nil)

			return
		}
	}

	for _, d := range searchDomains {
		if !panelDomainLike(d) {
			panelRes(w, "1", "搜索域格式不合法："+d, nil)

			return
		}
	}

	// 自动保存会在输入框失焦时提交整块 DNS 配置；和当前运行配置比对，
	// 没有实际变化就不写盘，日志也只记真正改动的项。
	cur := h.cfg.DNSConfig
	changed := make([]string, 0, 4)

	if cur.MagicDNS != magicDNS {
		changed = append(changed, "MagicDNS")
	}
	if !strings.EqualFold(strings.TrimSuffix(cur.BaseDomain, "."), baseDomain) {
		changed = append(changed, "基础域名")
	}
	if !panelSameStrings(cur.Nameservers.Global, nameservers) {
		changed = append(changed, "DNS 服务器")
	}
	if !panelSameStrings(cur.SearchDomains, searchDomains) {
		changed = append(changed, "搜索域")
	}

	if len(changed) == 0 {
		panelRes(w, "0", "DNS 配置未修改", "")

		return
	}

	if err := panelWriteDNSBlock(panelConfigPath(), magicDNS, baseDomain, nameservers, searchDomains); err != nil {
		panelRes(w, "1", "写入 DNS 配置失败："+err.Error(), nil)

		return
	}

	h.panelLog(ctx, r, "dns.update", strings.Join(changed, "、"), "修改 DNS 配置："+strings.Join(changed, "、"))
	panelRes(w, "0", "DNS 配置已保存，重启 headscale 后生效", "")
}

func panelSameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}

func panelFQDN(s string) bool {
	if len(s) < 3 || len(s) > 253 || !strings.Contains(s, ".") {
		return false
	}

	for _, part := range strings.Split(s, ".") {
		if part == "" || len(part) > 63 {
			return false
		}
		for i, ch := range part {
			ok := ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '-'
			if !ok {
				return false
			}
			if ch == '-' && (i == 0 || i == len(part)-1) {
				return false
			}
		}
	}

	tld := s[strings.LastIndex(s, ".")+1:]
	return len(tld) >= 2
}

func panelDomainLike(s string) bool {
	if len(s) == 0 || len(s) > 253 {
		return false
	}

	for _, ch := range s {
		ok := ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '.' || ch == '-'
		if !ok {
			return false
		}
	}

	return true
}

func panelIsIP(s string) bool {
	v4 := strings.Count(s, ".") == 3 && !strings.Contains(s, ":")
	v6 := strings.Count(s, ":") >= 2

	return v4 || v6
}

func panelConfigPath() string {
	args := os.Args

	for i, a := range args {
		if a == "-c" || a == "--config" {
			if i+1 < len(args) {
				return args[i+1]
			}
		}
		if strings.HasPrefix(a, "--config=") {
			return strings.TrimPrefix(a, "--config=")
		}
	}

	return "/etc/headscale/config.yaml"
}

// panelSetConfigScalar 更新 config.yaml 里一个顶层标量键。
func panelSetConfigScalar(key, value string) error {
	path := panelConfigPath()

	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	lines := strings.Split(string(raw), "\n")
	prefix := key + ":"
	found := false

	for i, line := range lines {
		if strings.HasPrefix(line, prefix) {
			lines[i] = prefix + " '" + strings.ReplaceAll(value, "'", "''") + "'"
			found = true

			break
		}
	}

	if !found {
		lines = append(lines, prefix+" '"+strings.ReplaceAll(value, "'", "''")+"'")
	}

	return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644)
}

// panelExtractBlock 从若干行里取出以匹配行开头的一块（含其子行）。
//
// 子行的判定不能只看「有没有缩进」：YAML 里同级的下一个键也有缩进，
// 一路收下去会把后面的 search_domains 也吞进 split 块。这里按缩进比较 ——
// 比匹配行更深的算子行；同缩进但以 "- " 开头的算序列项；其余就是下一个键。
func panelExtractBlock(lines []string, match func(string) bool) []string {
	var out []string

	baseIndent := -1

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		if baseIndent < 0 {
			if match(line) {
				out = append(out, line)
				baseIndent = len(line) - len(strings.TrimLeft(line, " "))
			}

			continue
		}

		if trimmed == "" {
			out = append(out, line)

			continue
		}

		indent := len(line) - len(strings.TrimLeft(line, " "))
		if indent > baseIndent || (indent == baseIndent && strings.HasPrefix(trimmed, "- ")) {
			out = append(out, line)

			continue
		}

		break
	}

	for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}

	return out
}

// panelWriteDNSBlock 把 config.yaml 的 dns: 段整体替换掉。
// 只动这一段，文件其余部分（和其它注释）保持原样。
func panelWriteDNSBlock(path string, magicDNS bool, baseDomain string, nameservers, searchDomains []string) error {

	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	lines := strings.Split(string(raw), "\n")

	// 定位现有 dns: 段。空行和缩进行属于段内，第一个顶格行是段外。
	start := -1

	for i, line := range lines {
		if strings.HasPrefix(line, "dns:") {
			start = i

			break
		}
	}

	end := len(lines)

	if start >= 0 {
		for i := start + 1; i < len(lines); i++ {
			line := lines[i]
			if line == "" || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
				continue
			}
			end = i

			break
		}
	}

	// dns 段里还有 split DNS 和 extra_records，这两块本函数不改，
	// 但要原样搬回去 —— 否则保存一次 DNS 就把用户配的分域解析静默清空。
	var splitBlock, extraBlock []string

	if start >= 0 {
		body := lines[start+1 : end]
		splitBlock = panelExtractBlock(body, func(l string) bool {
			return strings.HasPrefix(l, "    split:")
		})
		extraBlock = panelExtractBlock(body, func(l string) bool {
			return strings.HasPrefix(l, "  extra_records:")
		})
	}

	var block strings.Builder

	block.WriteString("dns:\n")

	if magicDNS {
		block.WriteString("  magic_dns: true\n")
	} else {
		block.WriteString("  magic_dns: false\n")
	}

	if baseDomain != "" {
		block.WriteString("  base_domain: " + baseDomain + "\n")
	} else {
		block.WriteString("  base_domain: \"\"\n")
	}

	block.WriteString("  nameservers:\n")
	block.WriteString("    global:\n")

	for _, ns := range nameservers {
		block.WriteString("    - " + ns + "\n")
	}

	if len(splitBlock) > 0 {
		for _, l := range splitBlock {
			block.WriteString(l + "\n")
		}
	} else {
		block.WriteString("    split: {}\n")
	}

	if len(searchDomains) == 0 {
		block.WriteString("  search_domains: []\n")
	} else {
		block.WriteString("  search_domains:\n")
		for _, d := range searchDomains {
			block.WriteString("  - " + d + "\n")
		}
	}

	if len(extraBlock) > 0 {
		for _, l := range extraBlock {
			block.WriteString(l + "\n")
		}
	} else {
		block.WriteString("  extra_records: []\n")
	}

	var newLines []string

	if start < 0 {
		// 文件里没有 dns 段，追加到末尾
		newLines = append(newLines, lines...)
		newLines = append(newLines, strings.Split(strings.TrimRight(block.String(), "\n"), "\n")...)
	} else {
		newLines = append(newLines, lines[:start]...)
		newLines = append(newLines, strings.Split(strings.TrimRight(block.String(), "\n")+"\n", "\n")...)
		newLines = append(newLines, lines[end:]...)
	}

	return os.WriteFile(path, []byte(strings.Join(newLines, "\n")), 0o644)
}

// ---------------- 预授权密钥之外的小工具 ----------------
