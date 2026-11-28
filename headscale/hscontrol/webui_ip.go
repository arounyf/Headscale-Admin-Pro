package hscontrol

import (
	"strings"

	"github.com/rs/zerolog/log"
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

// recordLogWithLocation 异步写一条面板日志：动作描述 + 来源 IP。
// 写库不阻塞登录/注册请求。
func (h *Headscale) recordLogWithLocation(userID *uint, action, ip string) {
	// 在动作发生的这一刻决定是否带 IP，避免异步写库时设置又被改掉
	withIP := panelIPLogEnabled()
	ip = strings.TrimSpace(ip)

	go func() {
		msg := action
		if withIP && ip != "" {
			msg += "。IP地址：" + ip
		}

		if err := h.state.RecordLog(userID, msg); err != nil {
			log.Debug().Err(err).Msg("record panel log failed")
		}
	}()
}
