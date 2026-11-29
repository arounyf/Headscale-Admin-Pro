package hscontrol

import (
	"bufio"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"math"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"golang.org/x/crypto/pbkdf2"
	"golang.org/x/crypto/scrypt"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "github.com/juanfont/headscale/gen/go/headscale/v1"
	"github.com/juanfont/headscale/hscontrol/types"
)

// 面板后端逐步落到 headscale 里，这是 Web 前端（/web/）用的认证与 API。
//
// 和 gRPC/REST 的 /api/v1 不同：那条线是机器对机器（bearer token），这里是
// 浏览器会话（HttpOnly cookie）。用户账号和密码哈希直接复用 users 表里
// Flask 面板写下的自定义列，不迁移账号、不改密码格式。
const (
	webCookieName = "hs_web_session"
	webSessionTTL = 7 * 24 * time.Hour
)

func webJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (h *Headscale) webSecret() []byte {
	// 用 noise 私钥做 HMAC 密钥：进程内稳定、重启不变、不额外落文件。
	return h.noisePrivateKey.UntypedBytes()
}

func (h *Headscale) webSign(value string) string {
	mac := hmac.New(sha256.New, h.webSecret())
	mac.Write([]byte(value))

	return hex.EncodeToString(mac.Sum(nil))
}

// webSession 是浏览器会话 cookie 的内容。mode 是面板的「用户模式」：
// 管理员切成 user 之后，列表接口按普通用户过滤，看自己的节点/路由/密钥。
type webSession struct {
	UID  uint
	Mode string
	Exp  int64
}

// webRequestSecure 判断浏览器这一端是否 HTTPS。
// 直连看 TLS；放在 Nginx 后面时看 X-Forwarded-Proto；代理没传时退回 server_url。
func (h *Headscale) webRequestSecure(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
		return true
	}
	if u, err := url.Parse(h.cfg.ServerURL); err == nil {
		return strings.EqualFold(u.Scheme, "https")
	}

	return false
}

func (h *Headscale) setWebSession(w http.ResponseWriter, r *http.Request, userID uint) {
	h.setWebSessionMode(w, r, userID, "admin")
}

func (h *Headscale) setWebSessionMode(w http.ResponseWriter, r *http.Request, userID uint, mode string) {
	if mode != "user" {
		mode = "admin"
	}

	exp := time.Now().Add(webSessionTTL).Unix()
	value := fmt.Sprintf("%d|%s|%d", userID, mode, exp)
	http.SetCookie(w, &http.Cookie{
		Name:     webCookieName,
		Value:    value + "." + h.webSign(value),
		Path:     "/",
		HttpOnly: true,
		Secure:   h.webRequestSecure(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(webSessionTTL.Seconds()),
	})
}

// parseWebSession 校验签名并解出会话。旧的 `uid|exp` 两段格式仍然接受，
// 模式按 admin 处理 —— 升级时不会把已经登录的人踢下线。
func (h *Headscale) parseWebSession(r *http.Request) (webSession, bool) {
	cookie, err := r.Cookie(webCookieName)
	if err != nil {
		return webSession{}, false
	}

	parts := strings.SplitN(cookie.Value, ".", 2)
	if len(parts) != 2 {
		return webSession{}, false
	}
	if !hmac.Equal([]byte(parts[1]), []byte(h.webSign(parts[0]))) {
		return webSession{}, false
	}

	fields := strings.Split(parts[0], "|")

	var uid int64

	var mode string

	var exp int64

	switch len(fields) {
	case 2:
		if _, err := fmt.Sscanf(fields[0], "%d", &uid); err != nil {
			return webSession{}, false
		}
		if _, err := fmt.Sscanf(fields[1], "%d", &exp); err != nil {
			return webSession{}, false
		}
		mode = "admin"
	case 3:
		if _, err := fmt.Sscanf(fields[0], "%d", &uid); err != nil {
			return webSession{}, false
		}
		mode = fields[1]
		if _, err := fmt.Sscanf(fields[2], "%d", &exp); err != nil {
			return webSession{}, false
		}
	default:
		return webSession{}, false
	}

	if time.Now().Unix() > exp {
		return webSession{}, false
	}

	return webSession{UID: uint(uid), Mode: mode, Exp: exp}, true
}

// webSessionUser 返回当前会话用户；未登录或签名不对返回 false。
func (h *Headscale) webSessionUser(r *http.Request) (*types.User, bool) {
	sess, ok := h.parseWebSession(r)
	if !ok {
		return nil, false
	}

	user, err := h.state.GetUserByID(types.UserID(sess.UID))
	if err != nil {
		return nil, false
	}

	return user, true
}

func webUserPayload(user *types.User, admin types.UserAdminFields) map[string]any {
	return map[string]any{
		"id":           user.ID,
		"name":         user.Name,
		"display_name": user.DisplayName,
		"email":        user.Email,
		"role":         admin.Role,
		"expire":       admin.Expire,
		"enable":       admin.Enable,
		"cellphone":    admin.Cellphone,
		"node":         admin.Node,
		"route":        admin.Route,
		"created_at":   user.CreatedAt.Format(time.RFC3339),
	}
}

// checkWerkzeugPassword 兼容 Flask/Werkzeug 写进 users.password 的哈希。
// 目前生产是 scrypt:32768:8:1$salt$hex，这里同时支持 pbkdf2:sha256。
func checkWerkzeugPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 3 {
		return false
	}

	scheme, salt, want := parts[0], parts[1], parts[2]
	wantLen := len(want) / 2

	var got []byte

	switch {
	case strings.HasPrefix(scheme, "scrypt:"):
		var n, r, p int
		if _, err := fmt.Sscanf(scheme, "scrypt:%d:%d:%d", &n, &r, &p); err != nil {
			return false
		}

		key, err := scrypt.Key([]byte(password), []byte(salt), n, r, p, wantLen)
		if err != nil {
			return false
		}
		got = key
	case strings.HasPrefix(scheme, "pbkdf2:sha256:"):
		var iter int
		if _, err := fmt.Sscanf(scheme, "pbkdf2:sha256:%d", &iter); err != nil {
			return false
		}
		got = pbkdf2.Key([]byte(password), []byte(salt), iter, wantLen, sha256.New)
	default:
		return false
	}

	return subtle.ConstantTimeCompare([]byte(hex.EncodeToString(got)), []byte(want)) == 1
}

// WebLogin POST /api/web/login {username,password}
func (h *Headscale) WebLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username  string `json:"username"`
		Password  string `json:"password"`
		Vercode   string `json:"vercode"`
		CaptchaID string `json:"captcha_uuid"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		webJSON(w, http.StatusBadRequest, map[string]any{"code": 1, "msg": "请求格式错误"})

		return
	}

	if !webCaptchaCheck(req.CaptchaID, req.Vercode) {
		webJSON(w, http.StatusBadRequest, map[string]any{"code": 1, "msg": "验证码错误"})

		return
	}

	clientIP := webClientIP(r)
	lockKey := req.Username + "|" + clientIP

	if minutes, locked := webLoginLocked(lockKey); locked {
		webJSON(w, http.StatusForbidden, map[string]any{"code": 1, "msg": fmt.Sprintf("登录失败次数过多，请 %d 分钟后再试", minutes)})

		return
	}

	user, err := h.state.GetUserByName(req.Username)
	if err != nil {
		webLoginFail(lockKey)
		h.recordAudit(nil, "login", strings.TrimSpace(req.Username), "failure", "登录失败：用户名不存在", clientIP)
		webJSON(w, http.StatusUnauthorized, map[string]any{"code": 1, "msg": "用户名或密码错误"})

		return
	}

	admin, err := h.state.UserAdminFieldsByName(req.Username)
	if err != nil || admin.Password == "" || !checkWerkzeugPassword(admin.Password, req.Password) {
		webLoginFail(lockKey)
		h.recordAudit(&user.ID, "login", user.Name, "failure", "登录失败：密码错误", clientIP)
		webJSON(w, http.StatusUnauthorized, map[string]any{"code": 1, "msg": "用户名或密码错误"})

		return
	}

	if panelFlag(admin.Enable) != "1" {
		h.recordAudit(&user.ID, "login", user.Name, "failure", "登录失败：账号已停用", clientIP)
		webJSON(w, http.StatusForbidden, map[string]any{"code": 1, "msg": "账号已停用"})

		return
	}

	webLoginReset(lockKey)
	h.recordAudit(&user.ID, "login", user.Name, "success", "登录成功", clientIP)

	h.setWebSession(w, r, user.ID)
	webJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "登录成功", "data": webUserPayload(user, admin)})
}

// WebLogout POST /api/web/logout
func (h *Headscale) WebLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: webCookieName, Value: "", Path: "/", MaxAge: -1})
	webJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "已退出"})
}

// webLoginURL 返回前端登录页地址。v5.8 的前端是 Vue hash 路由，登录页在
// /web/#/login（不再是 layui 时代的 /web/login.html）。redirect 是登录成功后
// 要回到的服务端路径，比如节点注册页 /register/<auth_id>。
func webLoginURL(redirect string) string {
	if redirect == "" {
		return "/web/#/login"
	}

	return "/web/#/login?redirect=" + url.QueryEscape(redirect)
}

// WebLogoutPage GET /logout —— 浏览器直接访问的退出地址（layui 后台兜底）。
func (h *Headscale) WebLogoutPage(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: webCookieName, Value: "", Path: "/", MaxAge: -1})
	http.Redirect(w, r, webLoginURL(""), http.StatusFound)
}

// WebMe GET /api/web/me
func (h *Headscale) WebMe(w http.ResponseWriter, r *http.Request) {
	user, ok := h.webSessionUser(r)
	if !ok {
		webJSON(w, http.StatusUnauthorized, map[string]any{"code": 1, "msg": "未登录"})

		return
	}

	admin, _ := h.state.UserAdminFieldsByName(user.Name)
	payload := webUserPayload(user, admin)
	if sess, ok := h.parseWebSession(r); ok {
		payload["user_mode"] = sess.Mode == "user"
	}
	payload["server_url"] = h.cfg.ServerURL
	webJSON(w, http.StatusOK, map[string]any{"code": 0, "data": payload})
}

// WebUsers GET /api/web/users
func (h *Headscale) WebUsers(w http.ResponseWriter, r *http.Request) {
	user, ok := h.webSessionUser(r)
	if !ok {
		webJSON(w, http.StatusUnauthorized, map[string]any{"code": 1, "msg": "未登录"})

		return
	}

	admin, _ := h.state.UserAdminFieldsByName(user.Name)
	if admin.Role != "manager" {
		webJSON(w, http.StatusForbidden, map[string]any{"code": 1, "msg": "需要管理员权限"})

		return
	}

	users, err := h.state.ListAllUsers()
	if err != nil {
		webJSON(w, http.StatusInternalServerError, map[string]any{"code": 1, "msg": err.Error()})

		return
	}

	admins, _ := h.state.AllUserAdminFields()
	rows := make([]map[string]any, 0, len(users))

	for i := range users {
		rows = append(rows, webUserPayload(&users[i], admins[users[i].ID]))
	}

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "data": rows, "count": len(rows)})
}

// WebUsage GET /api/web/usage：按用户汇总节点与今日 DERP 流量。
func (h *Headscale) WebUsage(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		webJSON(w, http.StatusUnauthorized, map[string]any{"code": 1, "msg": "未登录"})

		return
	}

	resp, err := newHeadscaleV1APIServer(h).GetUsage(r.Context(), &v1.GetUsageRequest{})
	if err != nil {
		webJSON(w, http.StatusInternalServerError, map[string]any{"code": 1, "msg": err.Error()})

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

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "data": rows, "count": len(rows)})
}

func (h *Headscale) webRequireManager(w http.ResponseWriter, r *http.Request) (*types.User, bool) {
	user, ok := h.webSessionUser(r)
	if !ok {
		webJSON(w, http.StatusUnauthorized, map[string]any{"code": 1, "msg": "未登录"})

		return nil, false
	}

	admin, _ := h.state.UserAdminFieldsByName(user.Name)
	if admin.Role != "manager" {
		webJSON(w, http.StatusForbidden, map[string]any{"code": 1, "msg": "需要管理员权限"})

		return nil, false
	}

	return user, true
}

// WebNodes GET /api/web/nodes
func (h *Headscale) WebNodes(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webRequireManager(w, r); !ok {
		return
	}

	resp, err := newHeadscaleV1APIServer(h).ListNodes(r.Context(), &v1.ListNodesRequest{})
	if err != nil {
		webJSON(w, http.StatusInternalServerError, map[string]any{"code": 1, "msg": err.Error()})

		return
	}

	rows := make([]map[string]any, 0, len(resp.GetNodes()))
	for _, n := range resp.GetNodes() {
		name := n.GetGivenName()
		if name == "" {
			name = n.GetName()
		}

		user := ""
		if n.GetUser() != nil {
			user = n.GetUser().GetName()
		}

		lastSeen, expiry := "", ""
		if n.GetLastSeen() != nil {
			lastSeen = n.GetLastSeen().AsTime().Format(time.RFC3339)
		}
		if n.GetExpiry() != nil {
			expiry = n.GetExpiry().AsTime().Format(time.RFC3339)
		}

		rows = append(rows, map[string]any{
			"id":               n.GetId(),
			"name":             name,
			"user":             user,
			"ip":               strings.Join(n.GetIpAddresses(), ", "),
			"online":           n.GetOnline(),
			"last_seen":        lastSeen,
			"expiry":           expiry,
			"routes":           len(n.GetApprovedRoutes()),
			"approved_routes":  n.GetApprovedRoutes(),
			"available_routes": n.GetAvailableRoutes(),
			"tags":             n.GetTags(),
		})
	}

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "data": rows, "count": len(rows)})
}

// WebPreAuthKeys GET /api/web/preauthkeys
func (h *Headscale) WebPreAuthKeys(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webRequireManager(w, r); !ok {
		return
	}

	resp, err := newHeadscaleV1APIServer(h).ListPreAuthKeys(r.Context(), &v1.ListPreAuthKeysRequest{})
	if err != nil {
		webJSON(w, http.StatusInternalServerError, map[string]any{"code": 1, "msg": err.Error()})

		return
	}

	rows := make([]map[string]any, 0, len(resp.GetPreAuthKeys()))
	for _, k := range resp.GetPreAuthKeys() {
		user := ""
		if k.GetUser() != nil {
			user = k.GetUser().GetName()
		}

		expiration := ""
		if k.GetExpiration() != nil {
			expiration = k.GetExpiration().AsTime().Format(time.RFC3339)
		}

		rows = append(rows, map[string]any{
			"id":         k.GetId(),
			"key":        k.GetKey(),
			"user":       user,
			"reusable":   k.GetReusable(),
			"ephemeral":  k.GetEphemeral(),
			"used":       k.GetUsed(),
			"expiration": expiration,
		})
	}

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "data": rows, "count": len(rows)})
}

func (h *Headscale) webDecode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		webJSON(w, http.StatusBadRequest, map[string]any{"code": 1, "msg": "请求格式错误"})

		return false
	}

	return true
}

func webRPCError(w http.ResponseWriter, err error) {
	msg := err.Error()
	if st, ok := status.FromError(err); ok {
		msg = st.Message()
	}

	webJSON(w, http.StatusBadRequest, map[string]any{"code": 1, "msg": msg})
}

// WebNodeRename POST /api/web/node/rename {id,name}
func (h *Headscale) WebNodeRename(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webRequireManager(w, r); !ok {
		return
	}

	var req struct {
		ID   uint64 `json:"id"`
		Name string `json:"name"`
	}
	if !h.webDecode(w, r, &req) {
		return
	}

	if _, err := newHeadscaleV1APIServer(h).RenameNode(r.Context(), &v1.RenameNodeRequest{
		NodeId:  req.ID,
		NewName: req.Name,
	}); err != nil {
		webRPCError(w, err)

		return
	}

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "已重命名"})
}

// WebNodeDelete POST /api/web/node/delete {id}
func (h *Headscale) WebNodeDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webRequireManager(w, r); !ok {
		return
	}

	var req struct {
		ID uint64 `json:"id"`
	}
	if !h.webDecode(w, r, &req) {
		return
	}

	if _, err := newHeadscaleV1APIServer(h).DeleteNode(r.Context(), &v1.DeleteNodeRequest{NodeId: req.ID}); err != nil {
		webRPCError(w, err)

		return
	}

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "已删除"})
}

// WebNodeTags POST /api/web/node/tags {id,tags}
func (h *Headscale) WebNodeTags(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webRequireManager(w, r); !ok {
		return
	}

	var req struct {
		ID   uint64   `json:"id"`
		Tags []string `json:"tags"`
	}
	if !h.webDecode(w, r, &req) {
		return
	}

	if _, err := newHeadscaleV1APIServer(h).SetTags(r.Context(), &v1.SetTagsRequest{
		NodeId: req.ID,
		Tags:   req.Tags,
	}); err != nil {
		webRPCError(w, err)

		return
	}

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "标签已更新"})
}

// WebNodeRoutes POST /api/web/node/routes {id,routes}
func (h *Headscale) WebNodeRoutes(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webRequireManager(w, r); !ok {
		return
	}

	var req struct {
		ID     uint64   `json:"id"`
		Routes []string `json:"routes"`
	}
	if !h.webDecode(w, r, &req) {
		return
	}

	if _, err := newHeadscaleV1APIServer(h).SetApprovedRoutes(r.Context(), &v1.SetApprovedRoutesRequest{
		NodeId: req.ID,
		Routes: req.Routes,
	}); err != nil {
		webRPCError(w, err)

		return
	}

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "路由已更新"})
}

// WebPreAuthKeyCreate POST /api/web/preauthkey/create {user,reusable,ephemeral,days,tags}
func (h *Headscale) WebPreAuthKeyCreate(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webRequireManager(w, r); !ok {
		return
	}

	var req struct {
		User      uint64   `json:"user"`
		Reusable  bool     `json:"reusable"`
		Ephemeral bool     `json:"ephemeral"`
		Days      int      `json:"days"`
		Tags      []string `json:"tags"`
	}
	if !h.webDecode(w, r, &req) {
		return
	}

	var expiration *timestamppb.Timestamp
	if req.Days > 0 {
		expiration = timestamppb.New(time.Now().Add(time.Duration(req.Days) * 24 * time.Hour))
	}

	resp, err := newHeadscaleV1APIServer(h).CreatePreAuthKey(r.Context(), &v1.CreatePreAuthKeyRequest{
		User:       req.User,
		Reusable:   req.Reusable,
		Ephemeral:  req.Ephemeral,
		Expiration: expiration,
		AclTags:    req.Tags,
	})
	if err != nil {
		webRPCError(w, err)

		return
	}

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "已创建", "data": map[string]any{
		"key": resp.GetPreAuthKey().GetKey(),
	}})
}

// WebPreAuthKeyDelete POST /api/web/preauthkey/delete {id}
func (h *Headscale) WebPreAuthKeyDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webRequireManager(w, r); !ok {
		return
	}

	var req struct {
		ID uint64 `json:"id"`
	}
	if !h.webDecode(w, r, &req) {
		return
	}

	if _, err := newHeadscaleV1APIServer(h).DeletePreAuthKey(r.Context(), &v1.DeletePreAuthKeyRequest{Id: req.ID}); err != nil {
		webRPCError(w, err)

		return
	}

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "已删除"})
}

// werkzeugPasswordHash 生成与 Flask/Werkzeug 兼容的 scrypt 哈希。
func werkzeugPasswordHash(password string) (string, error) {
	saltBytes := make([]byte, 16)
	if _, err := rand.Read(saltBytes); err != nil {
		return "", err
	}
	salt := hex.EncodeToString(saltBytes)

	key, err := scrypt.Key([]byte(password), []byte(salt), 32768, 8, 1, 32)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("scrypt:32768:8:1$%s$%s", salt, hex.EncodeToString(key)), nil
}

// WebUserCreate POST /api/web/user/create
func (h *Headscale) WebUserCreate(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webRequireManager(w, r); !ok {
		return
	}

	var req struct {
		Name        string `json:"name"`
		DisplayName string `json:"display_name"`
		Email       string `json:"email"`
		Password    string `json:"password"`
		Role        string `json:"role"`
		Expire      string `json:"expire"`
		Cellphone   string `json:"cellphone"`
		Node        string `json:"node"`
		Route       string `json:"route"`
	}
	if !h.webDecode(w, r, &req) {
		return
	}

	if req.Name == "" {
		webJSON(w, http.StatusBadRequest, map[string]any{"code": 1, "msg": "用户名不能为空"})

		return
	}

	hash := ""
	if req.Password != "" {
		var err error
		hash, err = werkzeugPasswordHash(req.Password)
		if err != nil {
			webJSON(w, http.StatusInternalServerError, map[string]any{"code": 1, "msg": err.Error()})

			return
		}
	}

	role := req.Role
	if role == "" {
		role = "user"
	}

	if _, err := newHeadscaleV1APIServer(h).CreateUser(r.Context(), &v1.CreateUserRequest{
		Name:        req.Name,
		DisplayName: req.DisplayName,
		Email:       req.Email,
		Password:    hash,
		Role:        role,
		Expire:      req.Expire,
		Cellphone:   req.Cellphone,
		Enable:      "1",
		Node:        req.Node,
		Route:       req.Route,
	}); err != nil {
		webRPCError(w, err)

		return
	}

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "用户已创建"})
}

// WebUserDelete POST /api/web/user/delete {id}
func (h *Headscale) WebUserDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webRequireManager(w, r); !ok {
		return
	}

	var req struct {
		ID uint64 `json:"id"`
	}
	if !h.webDecode(w, r, &req) {
		return
	}

	if _, err := newHeadscaleV1APIServer(h).DeleteUser(r.Context(), &v1.DeleteUserRequest{Id: req.ID}); err != nil {
		webRPCError(w, err)

		return
	}

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "用户已删除"})
}

// WebUserRename POST /api/web/user/rename {id,name}
func (h *Headscale) WebUserRename(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webRequireManager(w, r); !ok {
		return
	}

	var req struct {
		ID   uint64 `json:"id"`
		Name string `json:"name"`
	}
	if !h.webDecode(w, r, &req) {
		return
	}

	if _, err := newHeadscaleV1APIServer(h).RenameUser(r.Context(), &v1.RenameUserRequest{
		OldId:   req.ID,
		NewName: req.Name,
	}); err != nil {
		webRPCError(w, err)

		return
	}

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "已改名"})
}

// WebUserUpdate POST /api/web/user/update {id,enable?,expire?,role?,node?,route?,password?}
func (h *Headscale) WebUserUpdate(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webRequireManager(w, r); !ok {
		return
	}

	var req struct {
		ID       uint64  `json:"id"`
		Enable   *string `json:"enable"`
		Expire   *string `json:"expire"`
		Role     *string `json:"role"`
		Node     *string `json:"node"`
		Route    *string `json:"route"`
		Password *string `json:"password"`
	}
	if !h.webDecode(w, r, &req) {
		return
	}

	updates := map[string]string{}

	if req.Enable != nil {
		updates["enable"] = *req.Enable
	}
	if req.Expire != nil {
		updates["expire"] = *req.Expire
	}
	if req.Role != nil {
		updates["role"] = *req.Role
	}
	if req.Node != nil {
		updates["node"] = *req.Node
	}
	if req.Route != nil {
		updates["route"] = *req.Route
	}
	if req.Password != nil && *req.Password != "" {
		hash, err := werkzeugPasswordHash(*req.Password)
		if err != nil {
			webJSON(w, http.StatusInternalServerError, map[string]any{"code": 1, "msg": err.Error()})

			return
		}
		updates["password"] = hash
	}

	if err := h.state.UpdateUserAdminColumns(types.UserID(req.ID), updates); err != nil {
		webJSON(w, http.StatusBadRequest, map[string]any{"code": 1, "msg": err.Error()})

		return
	}

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "已更新"})
}

// WebACLGet GET /api/web/acl
func (h *Headscale) WebACLGet(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webRequireManager(w, r); !ok {
		return
	}

	resp, err := newHeadscaleV1APIServer(h).GetPolicy(r.Context(), &v1.GetPolicyRequest{})
	if err != nil {
		webRPCError(w, err)

		return
	}

	updated := ""
	if resp.GetUpdatedAt() != nil {
		updated = resp.GetUpdatedAt().AsTime().Format(time.RFC3339)
	}

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "data": map[string]any{
		"policy":     resp.GetPolicy(),
		"updated_at": updated,
	}})
}

// WebACLSet POST /api/web/acl {policy}
func (h *Headscale) WebACLSet(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webRequireManager(w, r); !ok {
		return
	}

	var req struct {
		Policy string `json:"policy"`
	}
	if !h.webDecode(w, r, &req) {
		return
	}

	if _, err := newHeadscaleV1APIServer(h).SetPolicy(r.Context(), &v1.SetPolicyRequest{Policy: req.Policy}); err != nil {
		webRPCError(w, err)

		return
	}

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "ACL 已保存并生效"})
}

// WebLogs GET /api/web/logs?limit=20&offset=0
func (h *Headscale) WebLogs(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webRequireManager(w, r); !ok {
		return
	}

	limit, offset := 20, 0
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	// layui table 传的是 page（从 1 开始），换算成 offset
	if v := r.URL.Query().Get("page"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			offset = (n - 1) * limit
		}
	} else if v := r.URL.Query().Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = n
		}
	}

	rows, total, err := h.state.ListLogs(limit, offset, 0, "")
	if err != nil {
		webJSON(w, http.StatusInternalServerError, map[string]any{"code": 1, "msg": err.Error()})

		return
	}

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "data": rows, "count": total})
}

// WebSysInfo GET /api/web/sysinfo
func (h *Headscale) WebSysInfo(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webRequireManager(w, r); !ok {
		return
	}

	load := ""
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		load = strings.TrimSpace(string(b))
	}

	var memTotal, memAvail uint64
	if b, err := os.ReadFile("/proc/meminfo"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			var (
				key string
				val uint64
			)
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

	var (
		diskTotal, diskFree uint64
		st                  syscall.Statfs_t
	)
	if err := syscall.Statfs("/", &st); err == nil {
		diskTotal = st.Blocks * uint64(st.Bsize)
		diskFree = st.Bavail * uint64(st.Bsize)
	}

	uptime := ""
	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		if fields := strings.Fields(string(b)); len(fields) > 0 {
			uptime = fields[0]
		}
	}

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "data": map[string]any{
		"load":        load,
		"mem_total":   memTotal,
		"mem_avail":   memAvail,
		"disk_total":  diskTotal,
		"disk_free":   diskFree,
		"uptime":      uptime,
		"server_time": time.Now().Format(time.RFC3339),
	}})
}

// WebSettings GET /api/web/settings：只读展示关键配置。
func (h *Headscale) WebSettings(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webRequireManager(w, r); !ok {
		return
	}

	cfg := h.cfg
	nameservers := append([]string(nil), cfg.DNSConfig.Nameservers.Global...)

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "data": map[string]any{
		"server_url":   cfg.ServerURL,
		"admin_url":    cfg.AdminURL,
		"listen_addr":  cfg.Addr,
		"metrics_addr": cfg.MetricsAddr,
		"base_domain":  cfg.BaseDomain,
		"derp_enabled": cfg.DERP.ServerEnabled,
		"magic_dns":    cfg.DNSConfig.MagicDNS,
		"nameservers":  nameservers,
		"server_time":  time.Now().Format(time.RFC3339),
	}})
}

const derpHistoryPath = "/var/lib/headscale/derp-history.jsonl"

const derpTrafficDir = "/var/lib/headscale/derp-traffic"

var derpRanges = map[string]struct {
	window time.Duration
	bucket time.Duration
}{
	"1h":  {time.Hour, time.Minute},
	"24h": {24 * time.Hour, 5 * time.Minute},
	"7d":  {7 * 24 * time.Hour, time.Hour},
	"30d": {30 * 24 * time.Hour, 2 * time.Hour},
}

// DerpHistoryLoop 每分钟把 DERP 流量汇总落盘，供趋势图和「使用情况」使用：
//   - derp-history.jsonl：全站累计，趋势图按相邻差值算速率
//     （以前由面板的 Flask 进程写，Flask 退役后改在这里）
//   - derp-traffic/<date>.jsonl：当天累计，带每个用户的收发，重启不丢
func (h *Headscale) DerpHistoryLoop() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		h.recordDerpTraffic()
	}
}

// derp-state.json 保存面板自己累计的 DERP 流量：
//
//	总累计（跨重启、跨天不清零）+ 今天的累计 + 按用户的累计。
//
// headscale 进程内的 ClientTrafficSnapshot 只给「今天、本进程」的数字，
// 重启或跨天就归零。这里用状态文件把增量一直累加上去，面板展示的才是
// 真正的累计值，趋势图也不会因为重启出现断崖。
const derpStatePath = "/var/lib/headscale/derp-state.json"

type derpPair struct {
	Sent uint64 `json:"sent"`
	Recv uint64 `json:"recv"`
}

type derpState struct {
	Seeded   bool                `json:"seeded"`
	Sent     uint64              `json:"sent"`
	Recv     uint64              `json:"recv"`
	Users    map[string]derpPair `json:"users"`
	Day      string              `json:"day"`
	DaySent  uint64              `json:"day_sent"`
	DayRecv  uint64              `json:"day_recv"`
	DayUsers map[string]derpPair `json:"day_users"`
}

var (
	derpStateMu  sync.Mutex
	derpLastSeen map[string]derpPair
)

func loadDerpState() derpState {
	st := derpState{}

	if b, err := os.ReadFile(derpStatePath); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	if st.Users == nil {
		st.Users = map[string]derpPair{}
	}
	if st.DayUsers == nil {
		st.DayUsers = map[string]derpPair{}
	}

	return st
}

func saveDerpState(st derpState) {
	b, err := json.Marshal(st)
	if err != nil {
		return
	}

	tmp := derpStatePath + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return
	}

	_ = os.Rename(tmp, derpStatePath)
}

// seedDerpState 第一次启用累计时，接着旧的 derp-history.jsonl 最后一条继续写，
// 升级前后趋势图不会出现断崖或尖峰。今天各用户/全站的累计从当天的采样文件里
// 恢复，升级那一刻数字也不跳。
func seedDerpState(st *derpState) {
	st.Seeded = true

	f, err := os.Open(derpHistoryPath)
	if err == nil {
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			var p struct {
				Sent uint64 `json:"sent"`
				Recv uint64 `json:"recv"`
			}
			if json.Unmarshal(scanner.Bytes(), &p) == nil {
				st.Sent, st.Recv = p.Sent, p.Recv
			}
		}
		_ = f.Close()
	}

	// 今天的采样文件已经记了当天累计，升级时把它接过来，
	// 「使用情况」里的数字不会因为换二进制又归零。
	day := time.Now().Format("2006-01-02")

	b, err := os.ReadFile(derpTrafficDir + "/" + day + ".jsonl")
	if err != nil {
		return
	}

	type dayLine struct {
		Sent  uint64              `json:"sent"`
		Recv  uint64              `json:"recv"`
		Users map[string]derpPair `json:"users"`
	}

	var first, last dayLine

	have := false

	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var p dayLine
		if json.Unmarshal([]byte(line), &p) != nil {
			continue
		}
		if !have {
			first = p
			have = true
		}
		last = p
	}

	if !have {
		return
	}

	st.Day = day
	if last.Sent > first.Sent {
		st.DaySent = last.Sent - first.Sent
	}
	if last.Recv > first.Recv {
		st.DayRecv = last.Recv - first.Recv
	}

	st.DayUsers = map[string]derpPair{}

	for name, lv := range last.Users {
		fv := first.Users[name]

		var d derpPair
		if lv.Sent > fv.Sent {
			d.Sent = lv.Sent - fv.Sent
		}
		if lv.Recv > fv.Recv {
			d.Recv = lv.Recv - fv.Recv
		}

		st.DayUsers[name] = d

		u := st.Users[name]
		u.Sent += d.Sent
		u.Recv += d.Recv
		st.Users[name] = u
	}
}

// recordDerpTraffic 每分钟把 DERP 流量增量累加到状态文件，并写趋势样本。
//
//   - derp-history.jsonl：全站累计（跨重启/跨天单调递增），趋势图按相邻差值算速率
//   - derp-traffic/<date>.jsonl：当天累计，带每个用户的收发
//   - derp-state.json：上述两份数据的源，重启后接着累计
func (h *Headscale) recordDerpTraffic() {
	if h.DERPServer == nil {
		return
	}

	// nodekey -> 用户名，用来把按客户端的流量归到用户
	nodeUser := make(map[string]string)

	for _, n := range nodesToProto(h.state, h.state.ListNodes()) {
		name := "未知用户"
		if n.GetUser() != nil && n.GetUser().GetName() != "" {
			name = n.GetUser().GetName()
		}
		nodeUser[n.GetNodeKey()] = name
	}

	derpStateMu.Lock()
	defer derpStateMu.Unlock()

	st := loadDerpState()
	if !st.Seeded {
		seedDerpState(&st)
	}

	now := time.Now()
	today := now.Format("2006-01-02")

	if st.Day != today {
		// 跨天：当天累计归零，快照里的「今日」计数也重新开始
		st.Day = today
		st.DaySent, st.DayRecv = 0, 0
		st.DayUsers = map[string]derpPair{}
		derpLastSeen = map[string]derpPair{}
	}
	if derpLastSeen == nil {
		// 进程刚启动：进程内的快照从 0 重新累计，不能拿重启前的值做差
		derpLastSeen = map[string]derpPair{}
	}

	for nodeKey, cur := range h.DERPServer.ClientTrafficSnapshot() {
		prev := derpLastSeen[nodeKey]

		// 计数器回退（重启/跨天）时，当前值就是重启后的新流量
		ds, dr := cur.Sent, cur.Recv
		if cur.Sent >= prev.Sent {
			ds = cur.Sent - prev.Sent
		}
		if cur.Recv >= prev.Recv {
			dr = cur.Recv - prev.Recv
		}

		derpLastSeen[nodeKey] = derpPair{Sent: cur.Sent, Recv: cur.Recv}

		st.Sent += ds
		st.Recv += dr
		st.DaySent += ds
		st.DayRecv += dr

		name := nodeUser[nodeKey]
		if name == "" {
			name = "未知用户"
		}

		u := st.Users[name]
		u.Sent += ds
		u.Recv += dr
		st.Users[name] = u

		d := st.DayUsers[name]
		d.Sent += ds
		d.Recv += dr
		st.DayUsers[name] = d
	}

	saveDerpState(st)

	f, err := os.OpenFile(derpHistoryPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err == nil {
		_, _ = fmt.Fprintf(f, "{\"ts\":%d,\"sent\":%d,\"recv\":%d}\n", now.Unix(), st.Sent, st.Recv)
		_ = f.Close()
	}

	if err := os.MkdirAll(derpTrafficDir, 0o755); err == nil {
		path := derpTrafficDir + "/" + today + ".jsonl"

		tf, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err == nil {
			usersJSON, _ := json.Marshal(st.DayUsers)
			_, _ = fmt.Fprintf(tf, "{\"ts\":%d,\"sent\":%d,\"recv\":%d,\"users\":%s}\n",
				now.Unix(), st.DaySent, st.DayRecv, usersJSON)
			_ = tf.Close()
		}

		h.cleanupDerpTraffic(now)
	}
}

// cleanupDerpTraffic 删除超过保留天数的按天文件（默认 30 天）。
func (h *Headscale) cleanupDerpTraffic(now time.Time) {
	entries, err := os.ReadDir(derpTrafficDir)
	if err != nil {
		return
	}

	cutoff := now.AddDate(0, 0, -30)

	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".jsonl") {
			continue
		}

		day, err := time.ParseInLocation("2006-01-02", strings.TrimSuffix(name, ".jsonl"), time.Local)
		if err != nil {
			continue
		}

		if day.Before(cutoff) {
			_ = os.Remove(derpTrafficDir + "/" + name)
		}
	}
}

// WebDerpTraffic GET /api/web/derp_traffic?range=1h|24h|7d|30d
func (h *Headscale) WebDerpTraffic(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webRequireManager(w, r); !ok {
		return
	}

	spec, ok := derpRanges[r.URL.Query().Get("range")]
	if !ok {
		spec = derpRanges["24h"]
	}

	now := time.Now()
	start := now.Add(-spec.window).Unix()

	type point struct {
		TS   int64  `json:"ts"`
		Sent uint64 `json:"sent"`
		Recv uint64 `json:"recv"`
	}

	var points []point

	if f, err := os.Open(derpHistoryPath); err == nil {
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			var p point
			if err := json.Unmarshal(scanner.Bytes(), &p); err == nil && p.TS >= start {
				points = append(points, p)
			}
		}
		_ = f.Close()
	}

	// 相邻采样差 / 时间差 = 速率。累计值单调递增，负差（升级前的旧样本
	// 或手工改过文件）按 0 处理，避免图上出现负尖峰。
	type bucketAcc struct {
		sent, recv float64
		n          int
	}
	agg := map[int64]*bucketAcc{}

	for i := 1; i < len(points); i++ {
		dt := points[i].TS - points[i-1].TS
		if dt <= 0 {
			continue
		}

		var ds, dr uint64
		if points[i].Sent > points[i-1].Sent {
			ds = points[i].Sent - points[i-1].Sent
		}
		if points[i].Recv > points[i-1].Recv {
			dr = points[i].Recv - points[i-1].Recv
		}

		b := points[i].TS / int64(spec.bucket.Seconds()) * int64(spec.bucket.Seconds())
		acc := agg[b]
		if acc == nil {
			acc = &bucketAcc{}
			agg[b] = acc
		}
		acc.sent += float64(ds) / float64(dt)
		acc.recv += float64(dr) / float64(dt)
		acc.n++
	}

	keys := make([]int64, 0, len(agg))
	for k := range agg {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })

	labels := make([]string, 0, len(keys))
	sent := make([]float64, 0, len(keys))
	recv := make([]float64, 0, len(keys))
	layout := "15:04"
	if spec.window > 24*time.Hour {
		layout = "01-02 15:04"
	}

	for _, k := range keys {
		acc := agg[k]
		labels = append(labels, time.Unix(k, 0).Format(layout))
		sent = append(sent, math.Round(acc.sent/float64(acc.n)*10)/10)
		recv = append(recv, math.Round(acc.recv/float64(acc.n)*10)/10)
	}

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "data": map[string]any{
		"labels":    labels,
		"sent":      sent,
		"recv":      recv,
		"available": len(points) > 1,
	}})
}

// ---------- 实时 DERP 流量 ----------
//
// 仪表盘的流量图是实时速率：每 2 秒把全站当日累计字节采一次样，相邻两次的
// 差除以间隔就是瞬时 B/s，曲线只保留最近 3 分钟。采样常驻，页面打开时就能
// 看到一段已经在走的曲线，不用先空等几秒。
const (
	derpLiveInterval = 2 * time.Second
	derpLiveWindow   = 3 * time.Minute
)

type derpLivePoint struct {
	TS   int64   `json:"ts"`
	Sent float64 `json:"sent"`
	Recv float64 `json:"recv"`
}

var (
	derpLiveMu     sync.Mutex
	derpLiveSeries []derpLivePoint
	derpLivePrev   derpPair
	derpLivePrevTS int64
)

// DerpLiveLoop 每 2 秒采一次实时速率。
func (h *Headscale) DerpLiveLoop() {
	ticker := time.NewTicker(derpLiveInterval)
	defer ticker.Stop()

	for range ticker.C {
		h.sampleDerpLive()
	}
}

func (h *Headscale) sampleDerpLive() {
	if h.DERPServer == nil {
		return
	}

	var sent, recv uint64

	for _, v := range h.DERPServer.ClientTrafficSnapshot() {
		sent += v.Sent
		recv += v.Recv
	}

	now := time.Now()

	derpLiveMu.Lock()
	defer derpLiveMu.Unlock()

	if derpLivePrevTS > 0 {
		if dt := now.Unix() - derpLivePrevTS; dt > 0 {
			var ds, dr uint64

			// 快照是「今天、本进程」的计数：跨天或重启会变小。
			// 这一拍按 0 处理，下一拍接着用新基数算差值。
			if sent >= derpLivePrev.Sent {
				ds = sent - derpLivePrev.Sent
			}
			if recv >= derpLivePrev.Recv {
				dr = recv - derpLivePrev.Recv
			}

			derpLiveSeries = append(derpLiveSeries, derpLivePoint{
				TS:   now.Unix(),
				Sent: math.Round(float64(ds)/float64(dt)*10) / 10,
				Recv: math.Round(float64(dr)/float64(dt)*10) / 10,
			})
		}
	}

	derpLivePrev = derpPair{Sent: sent, Recv: recv}
	derpLivePrevTS = now.Unix()

	cutoff := now.Add(-derpLiveWindow).Unix()

	trim := 0
	for trim < len(derpLiveSeries) && derpLiveSeries[trim].TS < cutoff {
		trim++
	}
	if trim > 0 {
		derpLiveSeries = derpLiveSeries[trim:]
	}
}

// WebDerpLive GET /api/web/derp_live：最近 3 分钟的实时收发速率（B/s）。
func (h *Headscale) WebDerpLive(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webRequireManager(w, r); !ok {
		return
	}

	derpLiveMu.Lock()
	labels := make([]string, 0, len(derpLiveSeries))
	sent := make([]float64, 0, len(derpLiveSeries))
	recv := make([]float64, 0, len(derpLiveSeries))

	for _, p := range derpLiveSeries {
		labels = append(labels, time.Unix(p.TS, 0).Format("15:04:05"))
		sent = append(sent, p.Sent)
		recv = append(recv, p.Recv)
	}

	curSent, curRecv := 0.0, 0.0
	if n := len(derpLiveSeries); n > 0 {
		curSent = derpLiveSeries[n-1].Sent
		curRecv = derpLiveSeries[n-1].Recv
	}
	derpLiveMu.Unlock()

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "data": map[string]any{
		"labels":     labels,
		"sent":       sent,
		"recv":       recv,
		"sent_speed": curSent,
		"recv_speed": curRecv,
		"available":  len(labels) > 1,
	}})
}

// ---------- 用户分析汇总 ----------

type userStatTrafficLine struct {
	TS    int64                      `json:"ts"`
	Users map[string]json.RawMessage `json:"users"`
}

// readUserTrafficDay 读一天的用户流量采样（每分钟一行，users 是当天累计）。
// users 里新旧两种写法都有（{"sent":x,"recv":y} 和 [x,y]），统一留给
// parseTrafficPair 处理，避免一行解析失败就把整分钟的样本丢掉。
func readUserTrafficDay(path string) []userStatTrafficLine {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	out := make([]userStatTrafficLine, 0, 1440)

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)

	for scanner.Scan() {
		var l userStatTrafficLine
		if json.Unmarshal(scanner.Bytes(), &l) == nil {
			out = append(out, l)
		}
	}

	return out
}

func parseTrafficPair(raw json.RawMessage) derpPair {
	var obj derpPair
	if json.Unmarshal(raw, &obj) == nil {
		return obj
	}

	var arr []uint64
	if json.Unmarshal(raw, &arr) == nil && len(arr) == 2 {
		return derpPair{Sent: arr[0], Recv: arr[1]}
	}

	return derpPair{}
}

// userTrafficTotal 按“正增量”累计当天流量。DERP 计数会随进程重启回退，
// 直接拿首尾差值会把重启前那段漏掉，这里只在计数增长时累加。
func userTrafficTotal(lines []userStatTrafficLine, name string) (uint64, uint64) {
	var totalSent, totalRecv uint64

	prev := derpPair{}
	for i, l := range lines {
		cur := parseTrafficPair(l.Users[name])
		if i > 0 {
			if cur.Sent >= prev.Sent {
				totalSent += cur.Sent - prev.Sent
			}
			if cur.Recv >= prev.Recv {
				totalRecv += cur.Recv - prev.Recv
			}
		}
		prev = cur
	}

	return totalSent, totalRecv
}

// WebUserStats GET /api/web/user_stats?user_id=1&days=7
//
// 用户详情弹窗里的分析汇总。1 天按小时分桶，其余按天分桶：
//   - sent / recv：derp-traffic 当天累计的区间差值（字节）
//   - logins：log 表里「登录成功」的次数
//   - nodes：节点按注册时间累加的节点数
func (h *Headscale) WebUserStats(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.webRequireManager(w, r); !ok {
		return
	}

	uid, _ := strconv.Atoi(r.URL.Query().Get("user_id"))
	if uid <= 0 {
		webJSON(w, http.StatusOK, map[string]any{"code": 1, "msg": "用户不存在", "data": nil})

		return
	}

	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	switch days {
	case 1, 3, 7, 15, 30:
	default:
		days = 7
	}

	user, err := h.state.GetUserByID(types.UserID(uid))
	if err != nil {
		webJSON(w, http.StatusOK, map[string]any{"code": 1, "msg": "用户不存在", "data": nil})

		return
	}

	now := time.Now()
	base := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	hourly := days == 1

	n := days
	if hourly {
		n = 24
	}

	labels := make([]string, n)
	ends := make([]time.Time, n)

	if hourly {
		for i := 0; i < n; i++ {
			labels[i] = fmt.Sprintf("%02d:00", i)

			end := base.Add(time.Duration(i+1) * time.Hour)
			if end.After(now) {
				end = now
			}
			ends[i] = end
		}
	} else {
		for i := 0; i < n; i++ {
			d := base.AddDate(0, 0, i-(n-1))
			labels[i] = d.Format("01-02")

			end := d.Add(24*time.Hour - time.Nanosecond)
			if end.After(now) {
				end = now
			}
			ends[i] = end
		}
	}

	sent := make([]float64, n)
	recv := make([]float64, n)

	if hourly {
		lines := readUserTrafficDay(derpTrafficDir + "/" + now.Format("2006-01-02") + ".jsonl")

		prev := derpPair{}
		for i, l := range lines {
			cur := parseTrafficPair(l.Users[user.Name])

			if i > 0 {
				var ds, dr uint64
				if cur.Sent >= prev.Sent {
					ds = cur.Sent - prev.Sent
				}
				if cur.Recv >= prev.Recv {
					dr = cur.Recv - prev.Recv
				}

				if hour := time.Unix(l.TS, 0).Local().Hour(); hour >= 0 && hour < n {
					sent[hour] += float64(ds)
					recv[hour] += float64(dr)
				}
			}

			prev = cur
		}
	} else {
		for i := 0; i < n; i++ {
			d := base.AddDate(0, 0, i-(n-1))
			lines := readUserTrafficDay(derpTrafficDir + "/" + d.Format("2006-01-02") + ".jsonl")
			ds, dr := userTrafficTotal(lines, user.Name)
			sent[i] = float64(ds)
			recv[i] = float64(dr)
		}
	}

	logins := make([]int, n)

	if times, err := h.state.UserLoginTimes(types.UserID(uid)); err == nil {
		start := base.AddDate(0, 0, -(n - 1))

		for _, t := range times {
			if hourly {
				if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
					logins[t.Hour()]++
				}

				continue
			}

			idx := int(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local).Sub(start) / (24 * time.Hour))
			if idx >= 0 && idx < n {
				logins[idx]++
			}
		}
	}

	created := make([]time.Time, 0)
	for _, nv := range h.state.ListNodesByUser(types.UserID(uid)).AsSlice() {
		created = append(created, nv.CreatedAt())
	}

	nodes := make([]int, n)

	for i, end := range ends {
		for _, c := range created {
			if !c.After(end) {
				nodes[i]++
			}
		}
	}

	totalSent, totalRecv, totalLogins := 0.0, 0.0, 0

	for i := 0; i < n; i++ {
		totalSent += sent[i]
		totalRecv += recv[i]
		totalLogins += logins[i]
	}

	webJSON(w, http.StatusOK, map[string]any{"code": 0, "data": map[string]any{
		"labels": labels,
		"sent":   sent,
		"recv":   recv,
		"logins": logins,
		"nodes":  nodes,
		"total": map[string]any{
			"sent":   totalSent,
			"recv":   totalRecv,
			"logins": totalLogins,
			"nodes":  len(created),
		},
	}})
}

// WebStatic 服务 /web/ 下的单页前端。
//
// 前端模板是 LayuiAdmin 商业授权，不进 git、不进镜像。部署时放到 data 挂载
// 目录下（/var/lib/headscale/web），升级清空 /app 也不会丢。
// webRoot 返回前端静态文件目录。优先 ./web（镜像内置），否则用 data 挂载下的 web。
func (h *Headscale) webRoot() string {
	// 优先用挂载目录里的前端（用户可自行替换），否则回落到镜像内置的 /web-dist
	if hasWebIndex("/var/lib/headscale/web") {
		return "/var/lib/headscale/web"
	}
	if hasWebIndex("./web") {
		return "./web"
	}
	if hasWebIndex("/web-dist") {
		return "/web-dist"
	}

	return "/var/lib/headscale/web"
}

func hasWebIndex(dir string) bool {
	_, err := os.Stat(dir + "/index.html")

	return err == nil
}

func (h *Headscale) WebStatic() http.Handler {
	fs := http.FileServer(http.Dir(h.webRoot()))
	return http.StripPrefix("/web/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 页面（.html）要求登录；登录页、注册页和静态资源放行
		path := r.URL.Path
		name := strings.TrimPrefix(path, "/")
		// SPA（Vue）首页放行：登录检查由前端路由自己完成，数据接口仍然要会话。
		if name == "" || name == "index.html" {
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			fs.ServeHTTP(w, r)

			return
		}
		// 旧的独立认证页面放行
		if (path == "" || path == "/" || strings.HasSuffix(name, ".html")) && name != "login.html" && name != "register.html" && name != "reg.html" && name != "forgot.html" {
			if _, ok := h.webSessionUser(r); !ok {
				http.Redirect(w, r, webLoginURL(""), http.StatusFound)
				return
			}
		}
		// 带内容 hash 的静态资源可以长期缓存；index.html 和其余入口保持
		// 不缓存，保证换版本后能立刻拿到新的入口。
		if strings.HasPrefix(name, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		}

		fs.ServeHTTP(w, r)
	}))
}

// ---------- 图形验证码 ----------
//
// 登录页（/web/#/login）里的 <img src="/get_captcha?captcha_uuid=...">。
// 原版面板用 Python 的 captcha 库画位图，这里不引第三方依赖，直接输出 SVG：
// 浏览器认、体积小；字形再加旋转、弯曲、噪点和位移滤镜，脚本识别难度高很多。
//
// 字形刻意用七段数码管线段拼，而不是 <text>：SVG 是文本格式，用 <text> 画
// 等于把验证码明文写进响应里，curl 一把就能读出来，验证码就形同虚设。拼线段
// 之后图片里只有坐标，明文只剩服务端内存里那一份。
//
// 存储是进程内 map，headscale 重启后已发出的验证码随之失效 —— 登录页拿到
// 「验证码错误」点一下图片刷新即可，不需要持久化。

const (
	webCaptchaLen      = 5
	webCaptchaW        = 132
	webCaptchaH        = 40
	webCaptchaTTL      = 5 * time.Minute
	webCaptchaAlphabet = "0123456789"
)

type webCaptchaEntry struct {
	code    string
	expires time.Time
}

var (
	webCaptchaMu    sync.Mutex
	webCaptchaStore = map[string]webCaptchaEntry{}
)

// webRand 返回 [0,n) 的密码学随机数（失败时退化为 0，只影响字形不影响安全）。
func webRand(n int) int {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}

	return int(v.Int64())
}

// webCaptchaPut 写入一条验证码并顺手清掉过期项，避免 map 无限增长。
func webCaptchaPut(id, code string) {
	now := time.Now()

	webCaptchaMu.Lock()
	defer webCaptchaMu.Unlock()

	for k, v := range webCaptchaStore {
		if now.After(v.expires) {
			delete(webCaptchaStore, k)
		}
	}

	webCaptchaStore[id] = webCaptchaEntry{code: code, expires: now.Add(webCaptchaTTL)}
}

// webCaptchaCheck 校验并消耗一条验证码（一次性，无论对错都删）。
func webCaptchaCheck(id, code string) bool {
	code = strings.TrimSpace(code)
	if id == "" || code == "" {
		return false
	}

	webCaptchaMu.Lock()
	entry, ok := webCaptchaStore[id]
	delete(webCaptchaStore, id)
	webCaptchaMu.Unlock()

	if !ok || time.Now().After(entry.expires) {
		return false
	}

	return strings.EqualFold(entry.code, code)
}

// 七段数码管的段：a 顶部、b 右上、c 右下、d 底部、e 左下、f 左上、g 中间。
const (
	segA = 1 << iota
	segB
	segC
	segD
	segE
	segF
	segG
)

// 每个数字点亮哪些段。
var webCaptchaDigitSegments = [10]int{
	segA | segB | segC | segD | segE | segF,        // 0
	segB | segC,                                    // 1
	segA | segB | segG | segE | segD,               // 2
	segA | segB | segG | segC | segD,               // 3
	segF | segG | segB | segC,                      // 4
	segA | segF | segG | segC | segD,               // 5
	segA | segF | segG | segE | segC | segD,        // 6
	segA | segB | segC,                             // 7
	segA | segB | segC | segD | segE | segF | segG, // 8
	segA | segB | segC | segD | segF | segG,        // 9
}

// 段的端点，局部坐标系 20x30，绘制时整体平移到各自的位置。
var webCaptchaSegmentLines = map[int][2][2]int{
	segA: {{3, 2}, {17, 2}},
	segB: {{17, 3}, {17, 14}},
	segC: {{17, 16}, {17, 27}},
	segD: {{3, 28}, {17, 28}},
	segE: {{3, 16}, {3, 27}},
	segF: {{3, 3}, {3, 14}},
	segG: {{3, 15}, {17, 15}},
}

// webCaptchaSegmentPath 把一段数码管线段画成带随机弯曲的二次贝塞尔曲线。
// 端点抖 ±2px、控制点再偏一点，模板匹配就没法按固定坐标抠字形了。
func webCaptchaSegmentPath(p [2][2]int) string {
	x1 := float64(p[0][0] + webRand(5) - 2)
	y1 := float64(p[0][1] + webRand(5) - 2)
	x2 := float64(p[1][0] + webRand(5) - 2)
	y2 := float64(p[1][1] + webRand(5) - 2)
	cx := (x1+x2)/2 + float64(webRand(5)-2)
	cy := (y1+y2)/2 + float64(webRand(5)-2)

	return fmt.Sprintf("M%.1f %.1f Q%.1f %.1f %.1f %.1f", x1, y1, cx, cy, x2, y2)
}

// webCaptchaSVG 把验证码画成 SVG。
//
// 除了七段字形本身，还叠了：随机旋转/缩放、逐段弯曲、背景色块、干扰曲线、
// 噪点，以及一层 feTurbulence 位移滤镜（把直线扭成轻微波纹）。这些都只是
// 视觉噪声，不影响服务端校验，但能明显抬高脚本切分和模板匹配的成本。
func webCaptchaSVG(code string) string {
	var b strings.Builder

	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d">`,
		webCaptchaW, webCaptchaH, webCaptchaW, webCaptchaH)

	bg := [...]string{"#f3f5f8", "#f6f4ef", "#eef3f8", "#f7f3f7"}[webRand(4)]
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="%s"/>`, webCaptchaW, webCaptchaH, bg)

	// 大色块：让背景不是单一颜色，阈值二值化不会那么干净。
	tints := [...]string{"#e7eefc", "#f0e9fb", "#e9f5ee", "#fdf0e3"}
	for range 2 {
		fmt.Fprintf(&b,
			`<ellipse cx="%d" cy="%d" rx="%d" ry="%d" fill="%s" opacity="0.55"/>`,
			webRand(webCaptchaW), webRand(webCaptchaH),
			40+webRand(40), 14+webRand(12), tints[webRand(len(tints))])
	}

	// 背景短划线
	for range 6 {
		x1, y1 := webRand(webCaptchaW), webRand(webCaptchaH)
		fmt.Fprintf(&b,
			`<path d="M%d %d q%d %d %d %d" fill="none" stroke="#d3d9e2" stroke-width="%.1f" opacity="0.8"/>`,
			x1, y1, webRand(13)-6, webRand(13)-6, webRand(21)-10, webRand(21)-10,
			1.0+float64(webRand(8))/10)
	}

	// 位移滤镜：把里面的直线轻微扭弯，OCR 的边缘/直线特征会变脏。
	fmt.Fprintf(&b,
		`<defs><filter id="warp" x="-10%%" y="-20%%" width="120%%" height="140%%">`+
			`<feTurbulence type="fractalNoise" baseFrequency="0.09" numOctaves="2" stitchTiles="stitch" seed="%d"/>`+
			`<feDisplacementMap in="SourceGraphic" scale="2.2" xChannelSelector="R" yChannelSelector="G"/>`+
			`</filter></defs>`, webRand(90)+1)

	b.WriteString(`<g filter="url(#warp)">`)

	colors := [...]string{"#14532d", "#155e75", "#6d28d9", "#b45309", "#be123c", "#1e3a8a", "#0f766e"}
	for i := 0; i < len(code); i++ {
		d := int(code[i] - '0')
		if d < 0 || d > 9 {
			continue
		}

		ox := 4 + i*25 + webRand(3) - 1
		oy := 4 + webRand(4)
		rotate := webRand(37) - 18 // -18° ~ +18°
		scale := 0.90 + float64(webRand(16))/100
		width := 2.6 + float64(webRand(9))/10

		fmt.Fprintf(&b,
			`<g transform="translate(%d %d) rotate(%d 10 15) scale(%.2f)">`,
			ox, oy, rotate, scale)
		fmt.Fprintf(&b,
			`<path fill="none" stroke="%s" stroke-width="%.1f" stroke-linecap="round" stroke-linejoin="round" d="`,
			colors[webRand(len(colors))], width)

		first := true
		for seg := segA; seg <= segG; seg <<= 1 {
			if webCaptchaDigitSegments[d]&seg == 0 {
				continue
			}
			if !first {
				b.WriteByte(' ')
			}
			b.WriteString(webCaptchaSegmentPath(webCaptchaSegmentLines[seg]))
			first = false
		}

		b.WriteString(`"/></g>`)
	}

	// 干扰曲线：故意穿过字形，颜色浅但带一点不透明度，切分阈值更难定。
	curveColors := [...]string{"#94a3b8", "#a8b3c4", "#c3cbd6", "#8b9bb0", "#b7a6d9"}
	for range 5 {
		fmt.Fprintf(&b,
			`<path d="M%d %d C%d %d %d %d %d %d" fill="none" stroke="%s" stroke-width="%.1f" opacity="%.2f"/>`,
			webRand(12)-6, webRand(webCaptchaH),
			webRand(webCaptchaW), webRand(webCaptchaH),
			webRand(webCaptchaW), webRand(webCaptchaH),
			webCaptchaW-webRand(12)+6, webRand(webCaptchaH),
			curveColors[webRand(len(curveColors))],
			0.9+float64(webRand(9))/10,
			0.30+float64(webRand(22))/100)
	}

	b.WriteString(`</g>`)

	// 噪点
	for range 46 {
		r := 0.6 + float64(webRand(11))/10
		fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="%.1f" fill="#aeb6c2" opacity="%.2f"/>`,
			webRand(webCaptchaW), webRand(webCaptchaH), r, 0.35+float64(webRand(30))/100)
	}

	b.WriteString(`</svg>`)

	return b.String()
}

// WebCaptcha GET /get_captcha?captcha_uuid=xxx
//
// 登录页和注册页都直接把这个地址塞进 <img>，所以既不能要求登录，也不能
// 被缓存 —— 每刷新一次就必须给一张新图。
func (h *Headscale) WebCaptcha(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("captcha_uuid")
	if id == "" {
		http.Error(w, "missing captcha_uuid", http.StatusBadRequest)

		return
	}

	code := make([]byte, webCaptchaLen)
	for i := range code {
		code[i] = webCaptchaAlphabet[webRand(len(webCaptchaAlphabet))]
	}

	webCaptchaPut(id, string(code))

	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(webCaptchaSVG(string(code))))
}

// ---------- 注册（节点落地页 + 用户自助注册） ----------

// panelConfigScalars 读 config.yaml 的顶层标量键。面板设置已经独立到
// panel_settings.yaml，这里只用来判断设置页提交的 server_url 有没有真的变化。
func panelConfigScalars() map[string]string {
	out := map[string]string{}

	b, err := os.ReadFile(panelConfigPath())
	if err != nil {
		return out
	}

	for _, line := range strings.Split(string(b), "\n") {
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}

		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}

		out[strings.TrimSpace(k)] = strings.Trim(strings.Trim(strings.TrimSpace(v), "'"), "\"")
	}

	return out
}

func panelFirstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}

	return ""
}

// panelRegConfig 返回（是否开放注册，默认到期天数，默认节点数）。
func panelRegConfig() (bool, int, int) {
	settings := readPanelSettings()

	open := settings["OPEN_USER_REG"] == "on"

	days := 7
	if v := settings["DEFAULT_REG_DAYS"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			days = n
		}
	}

	nodes := 3
	if v := settings["DEFAULT_NODE_COUNT"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			nodes = n
		}
	}

	return open, days, nodes
}

// panelResultTitleEN / panelResultDetailEN 给失败页的已知中文文案提供英文。
// 未知的（例如 headscale 返回的英文错误）原样输出。
func panelResultTitleEN(title string) string {
	switch title {
	case "节点注册失败":
		return "Node registration failed"
	case "节点不存在":
		return "Node not found"
	}

	return title
}

func panelResultDetailEN(detail string) string {
	switch detail {
	case "该节点不存在或无权查看":
		return "This node does not exist, or you do not have access."
	case "无效的节点 ID":
		return "Invalid node ID."
	}

	const prefix = "已超过该用户的节点数量限制（"
	if strings.HasPrefix(detail, prefix) && strings.HasSuffix(detail, " 台）") {
		n := strings.TrimSuffix(strings.TrimPrefix(detail, prefix), " 台）")

		return "Node limit exceeded for this user (" + n + " nodes)."
	}

	return detail
}

func panelWriteResultPage(w http.ResponseWriter, title, detail string, ok bool) {
	dotClass := "dot-fail"
	icon := `<svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M6 6l12 12M18 6L6 18"></path></svg>`
	iconClass := "error-ico"

	if ok {
		dotClass = "dot-ok"
		icon = `<svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12l5 5L19 7"></path></svg>`
		iconClass = "error-ico success"
	}

	titleEn := panelResultTitleEN(title)
	detailEn := panelResultDetailEN(detail)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)

	_, _ = fmt.Fprintf(w, `<!doctype html>
<html lang="zh-CN" data-title-zh="%s" data-title-en="%s"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>%s</title>
<script>
(function(){
  var lang='zh',theme=null;
  try{lang=localStorage.getItem('hs-lang')==='en'?'en':'zh';theme=localStorage.getItem('hs-theme');}catch(e){}
  var dark=theme?theme==='dark':!!(window.matchMedia&&window.matchMedia('(prefers-color-scheme: dark)').matches);
  document.documentElement.classList.toggle('dark',dark);
  document.documentElement.lang=lang==='en'?'en':'zh-CN';
  window.__hsLang=lang;
})();
</script>
<style>
:root{--bg:#f7f7f8;--card:#fff;--text:#1f2328;--muted:#6b7280;--red:#ef4444;--green:#22c55e}
*{box-sizing:border-box}
body{margin:0;background:var(--bg);color:var(--text);font-family:ui-sans-serif,-apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif;-webkit-font-smoothing:antialiased}
.wrap{width:min(560px,calc(100vw - 32px));margin:0 auto;padding:56px 0 72px}
.top{display:flex;align-items:center;gap:10px;margin-bottom:34px}
.logo{width:34px;height:34px;border-radius:9px;display:block}
.brand-name{font-size:15px;font-weight:650;letter-spacing:-.01em}
.brand-sub{font-size:11px;color:var(--muted);margin-top:1px}
.dot{margin-left:auto;width:10px;height:10px;border-radius:999px;flex:none}
.dot-fail{background:var(--red);box-shadow:0 0 0 4px rgba(239,68,68,.12)}
.dot-ok{background:var(--green);box-shadow:0 0 0 4px rgba(34,197,94,.12)}
.card{background:var(--card);border-radius:12px;box-shadow:0 1px 2px rgba(0,0,0,.05),0 10px 30px rgba(0,0,0,.05);padding:40px 28px;text-align:center}
.error-ico{width:56px;height:56px;border-radius:999px;background:#fef2f2;color:var(--red);display:grid;place-items:center;margin:0 auto 18px}
.error-ico.success{background:#f0fdf4;color:var(--green)}
.error-title{font-size:20px;font-weight:650;margin-bottom:8px;word-break:break-word}
.error-detail{color:var(--muted);font-size:13.5px;line-height:1.7;word-break:break-word;max-width:430px;margin:0 auto}
html.dark{--bg:#0f1115;--card:#171a21;--text:#e8eaed;--muted:#9aa0a6}
html.dark .error-ico{background:rgba(239,68,68,.12)}
html.dark .error-ico.success{background:rgba(34,197,94,.12)}
</style></head>
<body><div class="wrap">
<div class="top"><img class="logo" src="/web/favicon.svg" alt=""><div class="brand"><div class="brand-name">异地组网</div><div class="brand-sub">Headscale Admin Pro</div></div><span class="dot %s"></span></div>
<div class="card">
  <div class="%s">%s</div>
  <div class="error-title" data-zh="%s" data-en="%s">%s</div>
  <div class="error-detail" data-zh="%s" data-en="%s">%s</div>
</div>
</div>
<script>
(function(){
  var en = window.__hsLang === 'en';
  document.querySelectorAll('[data-zh]').forEach(function(el){
    var v = en ? el.getAttribute('data-en') : el.getAttribute('data-zh');
    if (v != null) el.textContent = v;
  });
  var title = document.documentElement.getAttribute(en ? 'data-title-en' : 'data-title-zh');
  if (title) document.title = title;
})();
</script>
</body></html>`,
		html.EscapeString(title), html.EscapeString(titleEn), html.EscapeString(title),
		dotClass, iconClass, icon,
		html.EscapeString(title), html.EscapeString(titleEn), html.EscapeString(title),
		html.EscapeString(detail), html.EscapeString(detailEn), html.EscapeString(detail))
}

type panelNodeSuccessData struct {
	ID          uint64
	Name        string
	Hostname    string
	IP          string
	User        string
	OS          string
	OSVersion   string
	Client      string
	Expiry      string
	IPv4        string
	IPv6        string
	ShortDomain string
	FQDN        string
	Tags        string
	Routes      string
	Online      bool
}

// panelWriteNodeSuccessPage 是节点注册成功页。布局参考 Tailscale Web 客户端的
// 设备页；语言和夜间模式跟随面板（localStorage 的 hs-lang / hs-theme）。
func panelWriteNodeSuccessPage(w http.ResponseWriter, d panelNodeSuccessData) {
	nodeName := d.Name
	if nodeName == "" {
		nodeName = d.Hostname
	}
	if nodeName == "" {
		nodeName = "新节点"
	}

	statusZh, statusEn := "已注册", "Registered"
	if d.Online {
		statusZh, statusEn = "已连接", "Connected"
	}

	row := func(zhLabel, enLabel, value string, copyable bool) string {
		if strings.TrimSpace(value) == "" {
			value = "-"
		}

		copyBtn := ""
		if copyable && value != "-" {
			copyBtn = `<button class="copy" type="button" onclick="copyText(this)" data-copy="` +
				html.EscapeString(value) + `" data-zh="复制" data-en="Copy">复制</button>`
		}

		return `<div class="drow"><span class="dk" data-zh="` + html.EscapeString(zhLabel) +
			`" data-en="` + html.EscapeString(enLabel) + `">` + html.EscapeString(zhLabel) +
			`</span><span class="dv">` + html.EscapeString(value) + copyBtn + `</span></div>`
	}

	osText := strings.TrimSpace(d.OS + " " + d.OSVersion)

	expiryRow := row("到期时间", "Key expiry", d.Expiry, false)
	if d.Expiry == "" {
		expiryRow = `<div class="drow"><span class="dk" data-zh="到期时间" data-en="Key expiry">到期时间</span><span class="dv"><span data-zh="永不过期" data-en="No expiry">永不过期</span></span></div>`
	}

	generalRows := row("所属用户", "Owner", d.User, false) +
		row("机器名", "Machine name", d.Hostname, true) +
		row("操作系统", "OS", osText, false) +
		row("节点 ID", "ID", strconv.FormatUint(d.ID, 10), true) +
		row("Tailscale 版本", "Tailscale version", d.Client, false) +
		expiryRow

	addressRows := row("Tailscale IPv4", "Tailscale IPv4", d.IPv4, true) +
		row("Tailscale IPv6", "Tailscale IPv6", d.IPv6, true) +
		row("短域名", "Short domain", d.ShortDomain, true) +
		row("完整域名", "Full domain", d.FQDN, true)

	extraCard := ""
	if d.Tags != "" || d.Routes != "" {
		extraCard = `<div class="card section-card"><div class="section-label" data-zh="标签与路由" data-en="Tags & routes">标签与路由</div>` +
			row("标签", "Tags", d.Tags, false) + row("已批准路由", "Approved routes", d.Routes, false) + `</div>`
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)

	_, _ = fmt.Fprintf(w, `<!doctype html>
<html lang="zh-CN" data-title-zh="节点注册成功" data-title-en="Node registered"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>节点注册成功</title>
<script>
(function(){
  var lang='zh',theme=null;
  try{lang=localStorage.getItem('hs-lang')==='en'?'en':'zh';theme=localStorage.getItem('hs-theme');}catch(e){}
  var dark=theme?theme==='dark':!!(window.matchMedia&&window.matchMedia('(prefers-color-scheme: dark)').matches);
  document.documentElement.classList.toggle('dark',dark);
  document.documentElement.lang=lang==='en'?'en':'zh-CN';
  window.__hsLang=lang;
})();
</script>
<style>
:root{--bg:#f7f7f8;--card:#fff;--text:#1f2328;--muted:#6b7280;--line:#ececee;--blue:#1a73e8}
*{box-sizing:border-box}
body{margin:0;background:var(--bg);color:var(--text);font-family:ui-sans-serif,-apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif;-webkit-font-smoothing:antialiased}
.wrap{width:min(560px,calc(100vw - 32px));margin:0 auto;padding:56px 0 72px}
.top{display:flex;align-items:center;gap:10px;margin-bottom:34px}
.logo{width:34px;height:34px;border-radius:9px;display:block}
.brand-name{font-size:15px;font-weight:650;letter-spacing:-.01em}
.brand-sub{font-size:11px;color:var(--muted);margin-top:1px}
.ok-dot{margin-left:auto;width:10px;height:10px;border-radius:999px;background:#22c55e;flex:none;box-shadow:0 0 0 4px rgba(34,197,94,.12)}
.eyebrow{margin:0 0 10px;color:var(--muted);font-size:11px;letter-spacing:.09em;text-transform:uppercase}
.card{background:var(--card);border-radius:12px;box-shadow:0 1px 2px rgba(0,0,0,.05),0 10px 30px rgba(0,0,0,.05);overflow:hidden}
.device{display:flex;align-items:center;gap:12px;padding:16px 18px}
.ico{width:38px;height:38px;border-radius:999px;background:#f3f4f6;display:grid;place-items:center;color:#111;flex:none}
.main{flex:1;min-width:0}
.name{font-size:15px;font-weight:650;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.status{margin-top:3px;display:flex;align-items:center;gap:6px;color:var(--muted);font-size:12.5px}
.dot{width:7px;height:7px;border-radius:999px;background:#22c55e;flex:none}
.ip{display:flex;align-items:center;gap:6px;font-size:14px;font-variant-numeric:tabular-nums;white-space:nowrap}
.chev{color:#9ca3af;font-size:15px}
.line{height:1px;background:var(--line);margin:0 18px}
.meta{display:flex;justify-content:space-between;gap:12px;padding:13px 18px;font-size:13.5px}
.meta .k{color:var(--muted);font-size:11px;letter-spacing:.07em;text-transform:uppercase}
.link{display:inline-flex;align-items:center;gap:6px;border:0;background:none;color:var(--blue);font-size:14px;cursor:pointer;padding:8px 0;font-family:inherit}
.link .chev{color:var(--blue)}
.back{display:inline-flex;align-items:center;gap:6px;color:var(--blue);font-size:14px;text-decoration:none;cursor:pointer;margin:2px 0 12px}
.back:hover{text-decoration:underline}
.title{font-size:26px;font-weight:650;letter-spacing:-.02em;margin:0 0 24px}
.section-card{padding:16px 18px;margin-top:14px}
.section-label{font-size:11px;letter-spacing:.08em;text-transform:uppercase;color:var(--muted);margin-bottom:12px}
.drow{display:flex;gap:16px;font-size:13.5px;line-height:1.7;padding:2px 0}
.drow .dk{width:140px;flex:none;color:var(--muted)}
.drow .dv{color:var(--text);word-break:break-all}
.copy{border:0;background:none;color:var(--blue);cursor:pointer;font-size:12.5px;padding:0 0 0 6px;font-family:inherit}
.copy:hover{text-decoration:underline}
.section{margin-top:26px}
.row{display:flex;align-items:center;gap:12px;padding:16px 18px;text-decoration:none;color:inherit}
.row .arrow{margin-left:auto;color:#9ca3af;font-size:18px}
.row .t{font-size:14.5px;font-weight:600}
.row .d{margin-top:3px;color:var(--muted);font-size:12.5px}
html.dark{--bg:#0f1115;--card:#171a21;--text:#e8eaed;--muted:#9aa0a6;--line:#262a33;--blue:#8ab4f8}
html.dark .ico{background:#22262f;color:#e8eaed}
html.dark .chev{color:#6b7280}
</style></head>
<body><div class="wrap">
<div class="top"><img class="logo" src="/web/favicon.svg" alt=""><div class="brand"><div class="brand-name">异地组网</div><div class="brand-sub">Headscale Admin Pro</div></div><span class="ok-dot"></span></div>

<div id="view-success">
<p class="eyebrow" data-zh="节点注册成功" data-en="Node registered">节点注册成功</p>
<div class="card">
  <div class="device">
    <div class="ico"><svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><rect x="3" y="4" width="18" height="12" rx="2"></rect><path d="M8 20h8M12 16v4"></path></svg></div>
    <div class="main"><div class="name">%s</div><div class="status"><span class="dot"></span><span data-zh="%s" data-en="%s">%s</span></div></div>
    <div class="ip">%s</div>
  </div>
  <div class="line"></div>
  <div class="meta"><span class="k" data-zh="所属用户" data-en="Owner">所属用户</span><span>%s</span></div>
</div>
<button class="link" type="button" onclick="showDetails()"><span data-zh="查看节点详情" data-en="View device details">查看节点详情</span><span class="chev">→</span></button>

<p class="eyebrow section" data-zh="接下来" data-en="Next steps">接下来</p>
<div class="card">
  <a class="row" href="/web/#/nodes"><div><div class="t" data-zh="管理节点" data-en="Manage nodes">管理节点</div><div class="d" data-zh="修改节点名、标签，审批路由" data-en="Rename nodes, edit tags and approve routes">修改节点名、标签，审批路由</div></div><span class="arrow">→</span></a>
  <div class="line"></div>
  <a class="row" href="/web/"><div><div class="t" data-zh="返回控制台" data-en="Back to console">返回控制台</div><div class="d" data-zh="用户、节点、路由和密钥的总览" data-en="Overview of users, nodes, routes and keys">用户、节点、路由和密钥的总览</div></div><span class="arrow">→</span></a>
</div>
</div>

<div id="view-details" hidden>
<a class="back" href="#" onclick="showSuccess(event)"><span data-zh="← 返回 " data-en="← Back to ">← 返回 </span><span>%s</span></a>
<h1 class="title" data-zh="节点详情" data-en="Device details">节点详情</h1>
<div class="card">
  <div class="device">
    <div class="ico"><svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><rect x="3" y="4" width="18" height="12" rx="2"></rect><path d="M8 20h8M12 16v4"></path></svg></div>
    <div class="main"><div class="name">%s</div><div class="status"><span class="dot"></span><span data-zh="%s" data-en="%s">%s</span></div></div>
    <div class="ip">%s</div>
  </div>
</div>
<div class="card section-card"><div class="section-label" data-zh="常规" data-en="General">常规</div>%s</div>
<div class="card section-card"><div class="section-label" data-zh="地址" data-en="Addresses">地址</div>%s</div>
%s
</div>
</div>
<script>
function syncView() {
  const details = location.hash === '#details';
  document.getElementById('view-success').hidden = details;
  document.getElementById('view-details').hidden = !details;
}
function showDetails() {
  location.hash = 'details';
  syncView();
  window.scrollTo(0, 0);
}
function showSuccess(e) {
  if (e) e.preventDefault();
  history.replaceState(null, '', location.pathname + location.search);
  syncView();
  window.scrollTo(0, 0);
}
window.addEventListener('hashchange', syncView);
window.addEventListener('popstate', syncView);
syncView();
function applyLang() {
  var en = window.__hsLang === 'en';
  document.querySelectorAll('[data-zh]').forEach(function(el){
    var v = en ? el.getAttribute('data-en') : el.getAttribute('data-zh');
    if (v != null) el.textContent = v;
  });
  var title = document.documentElement.getAttribute(en ? 'data-title-en' : 'data-title-zh');
  if (title) document.title = title;
}
applyLang();
function copyText(btn) {
  const text = btn.getAttribute('data-copy') || '';
  if (!text) return;
  const en = window.__hsLang === 'en';
  const done = () => {
    btn.textContent = en ? 'Copied' : '已复制';
    setTimeout(() => { btn.textContent = en ? 'Copy' : '复制'; }, 1200);
  };
  const fallback = () => {
    const ta = document.createElement('textarea');
    ta.value = text;
    ta.setAttribute('readonly', '');
    ta.style.position = 'fixed';
    ta.style.top = '-1000px';
    document.body.appendChild(ta);
    ta.select();
    try { document.execCommand('copy'); done(); } catch (e) {}
    document.body.removeChild(ta);
  };
  if (navigator.clipboard && window.isSecureContext) {
    navigator.clipboard.writeText(text).then(done).catch(fallback);
  } else {
    fallback();
  }
}
</script>
</body></html>`,
		html.EscapeString(nodeName), statusZh, statusEn, statusZh, html.EscapeString(d.IP), html.EscapeString(d.User),
		html.EscapeString(nodeName), html.EscapeString(nodeName), statusZh, statusEn, statusZh, html.EscapeString(d.IP),
		generalRows, addressRows, extraCard)
}

// panelRegisteredAuthIDs 记录本进程内 authID 对应的节点 ID。
// 注册成功后会跳到 /register/done/<id>；如果用户又打开旧的 authID 地址，
// 这里直接送回成功页，避免重复消费 authID 报 "node not found"。
var panelRegisteredAuthIDs sync.Map

// panelNodeSuccessData 把节点 proto 转成成功页需要的字段。
func (h *Headscale) panelNodeSuccessData(userName string, n *v1.Node) panelNodeSuccessData {
	data := panelNodeSuccessData{User: userName}
	if n == nil {
		return data
	}

	data.ID = n.GetId()
	data.Name = n.GetGivenName()
	data.Hostname = n.GetName()
	data.Online = n.GetOnline()
	data.Expiry = panelTS(n.GetExpiry())
	data.Tags = strings.Join(n.GetTags(), ", ")
	data.Routes = strings.Join(n.GetApprovedRoutes(), ", ")

	if host := n.GetHostInfo(); host != nil {
		data.OS = host.GetOs()
		data.OSVersion = host.GetOsVersion()
		data.Client = host.GetIpnVersion()
	}

	for _, addr := range n.GetIpAddresses() {
		if strings.Contains(addr, ":") {
			data.IPv6 = addr
		} else {
			data.IPv4 = addr
		}
	}

	data.ShortDomain = data.Name
	if data.ShortDomain == "" {
		data.ShortDomain = data.Hostname
	}

	if h.cfg.DNSConfig.MagicDNS && h.cfg.DNSConfig.BaseDomain != "" && data.ShortDomain != "" {
		data.FQDN = data.ShortDomain + "." + h.cfg.DNSConfig.BaseDomain
	}

	if data.IPv4 != "" {
		data.IP = data.IPv4
	} else {
		data.IP = data.IPv6
	}

	return data
}

// PanelRegisterPage GET /register/{auth_id}
//
// 节点用交互方式登录时，headscale 会把它重定向到 server_url/register/<auth_id>。
// 这里保留面板原来的体验：未登录先去登录，登录后自动把节点注册到当前用户名下。
func (h *Headscale) PanelRegisterPage(w http.ResponseWriter, r *http.Request) {
	authID := chi.URLParam(r, "auth_id")

	if nodeID, ok := panelRegisteredAuthIDs.Load(authID); ok {
		http.Redirect(w, r, fmt.Sprintf("/register/done/%d", nodeID), http.StatusSeeOther)

		return
	}

	user, ok := h.webSessionUser(r)
	if !ok {
		http.Redirect(w, r, webLoginURL("/register/"+authID), http.StatusFound)

		return
	}

	admin, _ := h.state.UserAdminFieldsByName(user.Name)

	// 节点数限制（user.node 列，空值不限制）
	if limit, err := strconv.Atoi(strings.TrimSpace(admin.Node)); err == nil && limit > 0 {
		count := 0

		for _, n := range nodesToProto(h.state, h.state.ListNodes()) {
			if n.GetUser() != nil && n.GetUser().GetId() == uint64(user.ID) {
				count++
			}
		}

		if count >= limit {
			panelWriteResultPage(w, "节点注册失败", fmt.Sprintf("已超过该用户的节点数量限制（%d 台）", limit), false)

			return
		}
	}

	resp, err := newHeadscaleV1APIServer(h).RegisterNode(r.Context(), &v1.RegisterNodeRequest{
		User: user.Name,
		Key:  authID,
	})
	if err != nil {
		panelWriteResultPage(w, "节点注册失败", panelHeadscaleErr(err), false)

		return
	}

	data := h.panelNodeSuccessData(user.Name, resp.GetNode())

	h.recordAudit(&user.ID, "node.register", data.IP, "success", "节点注册成功。节点IP："+data.IP, webClientIP(r))

	// 从节点注册流程进来的会话，注册成功后进入后台按普通用户视角展示，
	// 避免管理员看到全量数据。顶部的「用户视图」开关可以切回。
	h.setWebSessionMode(w, r, uint(user.ID), "user")

	// 跳到一个不消费 authID 的稳定地址，刷新变成重新渲染而不是再次注册。
	if data.ID > 0 {
		panelRegisteredAuthIDs.Store(authID, data.ID)
		http.Redirect(w, r, fmt.Sprintf("/register/done/%d", data.ID), http.StatusSeeOther)

		return
	}

	panelWriteNodeSuccessPage(w, data)
}

// PanelRegisterDone GET /register/done/{node_id}
// 注册成功后的稳定页面；刷新只重新渲染，不会再次消费 authID。
func (h *Headscale) PanelRegisterDone(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.panelCtx(r)
	if !ok {
		http.Redirect(w, r, webLoginURL(r.URL.RequestURI()), http.StatusFound)

		return
	}

	id, err := strconv.ParseUint(chi.URLParam(r, "node_id"), 10, 64)
	if err != nil {
		panelWriteResultPage(w, "节点不存在", "无效的节点 ID", false)

		return
	}

	node, ok := h.state.GetNodeByID(types.NodeID(id))
	if !ok || !ctx.showUser(node.UserID().Get()) {
		panelWriteResultPage(w, "节点不存在", "该节点不存在或无权查看", false)

		return
	}

	proto := node.Proto()
	userName := ctx.user.Name
	if proto.GetUser() != nil && proto.GetUser().GetName() != "" {
		userName = proto.GetUser().GetName()
	}

	panelWriteNodeSuccessPage(w, h.panelNodeSuccessData(userName, proto))
}

// WebReg POST /api/reg —— 用户自助注册（面板登录页的「注册账号」）。
// webRegFail 记录一条注册失败日志后返回错误。
func (h *Headscale) webRegFail(w http.ResponseWriter, r *http.Request, username, msg string) {
	h.recordAudit(nil, "register", username, "failure", "注册失败："+msg+"，用户 "+username, webClientIP(r))
	panelRes(w, "1", msg, "")
}

func (h *Headscale) WebReg(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()

	username := strings.TrimSpace(r.FormValue("username"))

	open, days, nodes := panelRegConfig()
	if !open {
		h.webRegFail(w, r, username, "当前服务器已关闭对外注册")

		return
	}

	password := r.FormValue("password")
	confirm := r.FormValue("confirmPassword")
	email := strings.TrimSpace(r.FormValue("email"))
	phone := strings.TrimSpace(r.FormValue("phone"))
	if phone == "" {
		phone = strings.TrimSpace(r.FormValue("cellphone"))
	}

	// 邮箱验证模式校验邮箱验证码，否则校验图形验证码
	emailVerify := panelEmailVerifyEnabled()
	if emailVerify {
		if !panelCheckEmailCode(email, r.FormValue("vercode")) {
			h.webRegFail(w, r, username, "邮箱验证码错误或已失效")

			return
		}
	} else if !webCaptchaCheck(r.FormValue("captcha_uuid"), r.FormValue("vercode")) {
		h.webRegFail(w, r, username, "验证码错误")

		return
	}

	// 校验规则与原面板的 RegisterForm 一致
	if !panelValidUsername(username) {
		h.webRegFail(w, r, username, "用户名必须以字母开头、3-20 位，只能包含字母、数字和连字符")

		return
	}

	if len(password) < 3 || len(password) > 20 {
		h.webRegFail(w, r, username, "密码长度需在 3 - 20 位之间")

		return
	}

	if strings.Contains(password, " ") {
		h.webRegFail(w, r, username, "密码不能包含空格")

		return
	}

	if confirm != "" && password != confirm {
		h.webRegFail(w, r, username, "两次输入的密码不一致")

		return
	}

	if !panelValidPhone(phone) {
		h.webRegFail(w, r, username, "手机号码不合法")

		return
	}

	if !panelValidEmail(email) {
		h.webRegFail(w, r, username, "请输入有效的电子邮件地址")

		return
	}

	if _, err := h.state.GetUserByName(username); err == nil {
		h.webRegFail(w, r, username, username+" 用户已注册！")

		return
	}

	if exists, err := h.state.UserEmailExists(email); err == nil && exists {
		h.webRegFail(w, r, username, email+" 邮箱已被注册！")

		return
	}

	hash, err := werkzeugScryptHash(password)
	if err != nil {
		h.webRegFail(w, r, username, "加密失败")

		return
	}

	// 用户名 admin 的注册者成为超级管理员（原面板的引导规则）；
	// 用户名唯一，所以这只在系统里还没有 admin 时生效。
	role := "user"
	if username == "admin" {
		role = "manager"
		days = 1000
	}

	enable := "1"
	if days == 0 {
		enable = "0"
	}
	if emailVerify {
		// 注册时已验证过邮箱，直接启用
		enable = "1"
	}

	expire := ""
	if days > 0 {
		expire = time.Now().Add(time.Duration(days) * 24 * time.Hour).Format(time.RFC3339)
	}

	resp, err := newHeadscaleV1APIServer(h).CreateUser(r.Context(), &v1.CreateUserRequest{
		Name:        username,
		DisplayName: username,
		Email:       email,
		Password:    hash,
		Expire:      expire,
		Cellphone:   phone,
		Role:        role,
		Enable:      enable,
		Route:       "0",
		Node:        strconv.Itoa(nodes),
	})
	if err != nil {
		h.webRegFail(w, r, username, err.Error())

		return
	}

	uid := uint(resp.GetUser().GetId())
	h.recordAudit(&uid, "register", username, "success", "新用户注册", webClientIP(r))

	panelRes(w, "0", "注册成功，请登录", "")
}

// panelValidUsername 与原面板 RegisterForm 的规则一致：
// 字母开头、3-20 位，之后只允许字母、数字和连字符。
func panelValidUsername(name string) bool {
	if len(name) < 3 || len(name) > 20 {
		return false
	}

	for i, ch := range name {
		if i == 0 {
			if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z') {
				return false
			}

			continue
		}

		ok := ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '-'
		if !ok {
			return false
		}
	}

	return true
}

var panelPhoneRegexp = regexp.MustCompile(`^(13[0-9]|14[01456879]|15[0-35-9]|16[2567]|17[0-8]|18[0-9]|19[0-35-9])\d{8}$`)

func panelValidPhone(phone string) bool {
	return panelPhoneRegexp.MatchString(phone)
}

func panelValidEmail(email string) bool {
	if email == "" || strings.ContainsAny(email, " \t\r\n") {
		return false
	}

	at := strings.LastIndex(email, "@")
	if at <= 0 || at == len(email)-1 {
		return false
	}

	domain := email[at+1:]

	return strings.Contains(domain, ".") && !strings.Contains(domain, "..")
}

// ---------- 登录失败锁定 ----------
//
// 和原面板一致：同一用户名 + 同一来源 IP 连续失败 5 次锁 15 分钟。
// 计数只放内存，headscale 重启就清空 —— 这是防止在线爆破的临时闸门，
// 不追求跨重启的准确性。

const (
	webLoginMaxFailures = 5
	webLoginLockWindow  = 15 * time.Minute
)

type webLoginFailure struct {
	Count    int
	LockedAt time.Time
}

var (
	webLoginMu       sync.Mutex
	webLoginFailures = map[string]webLoginFailure{}
)

func webClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}

	// 放在 nginx 后面时 RemoteAddr 是代理地址（私网或回环），真实客户端 IP
	// 在 X-Real-IP / X-Forwarded-For 里。公网直连时不信任这些头，避免伪造
	// 审计日志和登录失败锁定的键。
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" && net.ParseIP(xri) != nil {
			return xri
		}

		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			if first := strings.TrimSpace(strings.Split(xff, ",")[0]); first != "" && net.ParseIP(first) != nil {
				return first
			}
		}
	}

	return host
}

func webLoginLocked(key string) (int, bool) {
	webLoginMu.Lock()
	defer webLoginMu.Unlock()

	entry, ok := webLoginFailures[key]
	if !ok || entry.LockedAt.IsZero() {
		return 0, false
	}

	left := time.Until(entry.LockedAt.Add(webLoginLockWindow))
	if left <= 0 {
		delete(webLoginFailures, key)

		return 0, false
	}

	minutes := int(left.Minutes()) + 1

	return minutes, true
}

func webLoginFail(key string) {
	webLoginMu.Lock()
	defer webLoginMu.Unlock()

	now := time.Now()
	entry := webLoginFailures[key]

	if !entry.LockedAt.IsZero() && now.After(entry.LockedAt.Add(webLoginLockWindow)) {
		entry = webLoginFailure{}
	}

	entry.Count++

	if entry.Count >= webLoginMaxFailures {
		entry.LockedAt = now
	}

	webLoginFailures[key] = entry

	// 顺手清理过期的，防止 map 无限增长
	if len(webLoginFailures) > 1000 {
		for k, v := range webLoginFailures {
			if !v.LockedAt.IsZero() && now.After(v.LockedAt.Add(webLoginLockWindow)) {
				delete(webLoginFailures, k)
			}
		}
	}
}

func webLoginReset(key string) {
	webLoginMu.Lock()
	delete(webLoginFailures, key)
	webLoginMu.Unlock()
}
