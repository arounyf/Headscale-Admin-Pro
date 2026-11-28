package hscontrol

import (
	"strings"

	"github.com/rs/zerolog/log"

	"github.com/juanfont/headscale/hscontrol/state"
)

// 面板日志里的登录 IP。
//
// 设置页的「记录登录 IP」开关决定登录/注册/找回密码的日志里是否带上来
// 源 IP。只记录地址本身，不再查询归属地（外部 API 已移除）。
//
// 老部署的配置里可能只有 IP_API_SOURCE（none / tianapi / ipapi），
// 没有新开关时按它兼容：none 关闭，其余视为开启。
func panelIPLogEnabled() bool {
	settings := readPanelSettings()

	if v := strings.TrimSpace(settings["IP_LOG_ENABLED"]); v != "" {
		return v == "on" || v == "true" || v == "1"
	}

	legacy := strings.ToLower(strings.TrimSpace(panelFirstNonEmpty(
		settings["IP_API_SOURCE"],
		panelConfigScalars()["ip_api_source"],
	)))
	if legacy == "" {
		return true
	}

	return legacy != "none"
}

// recordAudit 写一条结构化审计：动作、对象、结果、来源 IP 和人类可读描述。
// 同步写库，保证同一次请求内的操作按顺序落盘；面板流量不高，这点延迟可以接受。
// 是否记录 IP 在动作发生的这一刻决定。
func (h *Headscale) recordAudit(userID *uint, action, target, result, detail, ip string) {
	ip = strings.TrimSpace(ip)
	if !panelIPLogEnabled() {
		ip = ""
	}

	if result == "" {
		result = "success"
	}

	entry := state.AuditEntry{
		UserID: userID,
		Action: action,
		Target: target,
		IP:     ip,
		Result: result,
		Detail: detail,
	}
	if err := h.state.RecordAudit(entry); err != nil {
		log.Debug().Err(err).Msg("record panel audit failed")
	}
}
