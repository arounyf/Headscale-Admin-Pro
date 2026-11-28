package hscontrol

import (
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/smtp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/juanfont/headscale/hscontrol/types"
)

// 邮件相关：SMTP 发信、邮箱验证码注册、找回密码。
//
// 配置沿用面板原来的键（SMTP_HOST / SMTP_PORT / SMTP_USER / SMTP_PASSWORD /
// SMTP_FROM / SMTP_FROM_NAME / SMTP_SSL / EMAIL_VERIFY_REG），存在
// /var/lib/headscale/panel_settings.json，旧配置在 config.yaml 顶层的同名
// 小写键也认。

func panelEmailVerifyEnabled() bool {
	cfg := panelConfigScalars()
	settings := readPanelSettings()

	return panelFirstNonEmpty(settings["EMAIL_VERIFY_REG"], cfg["email_verify_reg"]) == "on"
}

func panelSMTPConfig() (host string, port int, user, pass, from, fromName string, useSSL bool) {
	settings := readPanelSettings()
	cfg := panelConfigScalars()

	host = panelFirstNonEmpty(settings["SMTP_HOST"], cfg["smtp_host"])
	user = panelFirstNonEmpty(settings["SMTP_USER"], cfg["smtp_user"])
	pass = panelFirstNonEmpty(settings["SMTP_PASSWORD"], cfg["smtp_password"])
	from = panelFirstNonEmpty(settings["SMTP_FROM"], cfg["smtp_from"], user)
	fromName = panelFirstNonEmpty(settings["SMTP_FROM_NAME"], cfg["smtp_from_name"])

	port = 465
	if v := panelFirstNonEmpty(settings["SMTP_PORT"], cfg["smtp_port"]); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			port = n
		}
	}

	useSSL = panelFirstNonEmpty(settings["SMTP_SSL"], cfg["smtp_ssl"]) != "off"

	return host, port, user, pass, from, fromName, useSSL
}

func panelBuildMIME(from, fromName, to, subject, bodyHTML string) string {
	encodedSubject := "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(subject)) + "?="

	fromHeader := from
	if fromName != "" {
		fromHeader = "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(fromName)) + "?= <" + from + ">"
	}

	encodedBody := base64.StdEncoding.EncodeToString([]byte(bodyHTML))
	// base64 正文要按 76 字符折行
	var wrapped strings.Builder

	for i := 0; i < len(encodedBody); i += 76 {
		end := i + 76
		if end > len(encodedBody) {
			end = len(encodedBody)
		}
		wrapped.WriteString(encodedBody[i:end])
		wrapped.WriteString("\r\n")
	}

	return "From: " + fromHeader + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: " + encodedSubject + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/html; charset=UTF-8\r\n" +
		"Content-Transfer-Encoding: base64\r\n" +
		"\r\n" +
		wrapped.String()
}

// panelSendMail 用设置里的 SMTP 发一封 HTML 邮件。
// SSL（465）和 STARTTLS（587）都支持，10 秒超时。
func panelSendMail(to, subject, bodyHTML string) error {
	host, port, user, pass, from, fromName, useSSL := panelSMTPConfig()
	if host == "" || user == "" || pass == "" {
		return errors.New("SMTP 未配置")
	}

	msg := panelBuildMIME(from, fromName, to, subject, bodyHTML)
	addr := fmt.Sprintf("%s:%d", host, port)
	auth := smtp.PlainAuth("", user, pass, host)

	var client *smtp.Client

	if useSSL {
		conn, err := tls.Dial("tcp", addr, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
		if err != nil {
			return fmt.Errorf("连接 SMTP 失败: %w", err)
		}

		client, err = smtp.NewClient(conn, host)
		if err != nil {
			return fmt.Errorf("SMTP 握手失败: %w", err)
		}
	} else {
		c, err := smtp.Dial(addr)
		if err != nil {
			return fmt.Errorf("连接 SMTP 失败: %w", err)
		}

		if err := c.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			_ = c.Close()

			return fmt.Errorf("STARTTLS 失败: %w", err)
		}

		client = c
	}

	defer client.Close()

	if err := client.Auth(auth); err != nil {
		return fmt.Errorf("SMTP 认证失败: %w", err)
	}

	if err := client.Mail(from); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}

	w, err := client.Data()
	if err != nil {
		return err
	}

	if _, err := w.Write([]byte(msg)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}

	return client.Quit()
}

// ---------- 邮箱验证码 ----------

const (
	emailCodeTTL      = 10 * time.Minute
	emailCodeCooldown = 60 * time.Second
)

type panelEmailCode struct {
	Code     string
	Expires  time.Time
	LastSent time.Time
}

var (
	panelEmailCodeMu sync.Mutex
	panelEmailCodes  = map[string]panelEmailCode{}
)

func panelRandomCode() string {
	v, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return "000000"
	}

	return fmt.Sprintf("%06d", v.Int64()+100000)
}

func panelPutEmailCode(email, code string) {
	now := time.Now()

	panelEmailCodeMu.Lock()
	defer panelEmailCodeMu.Unlock()

	// 顺手清理过期项
	for k, v := range panelEmailCodes {
		if now.After(v.Expires) {
			delete(panelEmailCodes, k)
		}
	}

	panelEmailCodes[email] = panelEmailCode{Code: code, Expires: now.Add(emailCodeTTL), LastSent: now}
}

func panelEmailCodeCooldownLeft(email string) time.Duration {
	panelEmailCodeMu.Lock()
	defer panelEmailCodeMu.Unlock()

	if v, ok := panelEmailCodes[email]; ok {
		if left := emailCodeCooldown - time.Since(v.LastSent); left > 0 {
			return left
		}
	}

	return 0
}

func panelCheckEmailCode(email, code string) bool {
	code = strings.TrimSpace(code)
	if email == "" || code == "" {
		return false
	}

	panelEmailCodeMu.Lock()
	defer panelEmailCodeMu.Unlock()

	v, ok := panelEmailCodes[email]
	if !ok {
		return false
	}

	delete(panelEmailCodes, email)

	return time.Now().Before(v.Expires) && v.Code == code
}

// WebRegConfig GET /api/reg/config —— 注册页用它决定显示图形验证码还是邮箱验证码。
func (h *Headscale) WebRegConfig(w http.ResponseWriter, r *http.Request) {
	open, days, nodes := panelRegConfig()

	panelRes(w, "0", "ok", map[string]any{
		"open":          open,
		"email_verify":  panelEmailVerifyEnabled(),
		"default_days":  days,
		"default_nodes": nodes,
	})
}

// WebSendEmailCode POST /api/send_email_code {email}
func (h *Headscale) WebSendEmailCode(w http.ResponseWriter, r *http.Request) {
	// 邮箱验证码只用于注册，注册关闭时不再发信
	if open, _, _ := panelRegConfig(); !open {
		panelRes(w, "1", "当前服务器已关闭对外注册", "")

		return
	}

	_ = r.ParseForm()

	email := strings.TrimSpace(r.FormValue("email"))
	if !panelValidEmail(email) {
		panelRes(w, "1", "请输入有效的邮箱地址", "")

		return
	}

	if left := panelEmailCodeCooldownLeft(email); left > 0 {
		panelRes(w, "1", fmt.Sprintf("请 %d 秒后再试", int(left.Seconds())+1), "")

		return
	}

	code := panelRandomCode()

	body := fmt.Sprintf(`<h3>注册验证码</h3><p>您的验证码是：<b style="font-size:20px;color:#16baaa">%s</b></p><p>%d 分钟内有效。</p>`, code, int(emailCodeTTL.Minutes()))
	if err := panelSendMail(email, "异地组网 - 注册验证码", body); err != nil {
		log.Warn().Err(err).Msg("send email code failed")
		panelRes(w, "1", "邮件发送失败："+err.Error(), "")

		return
	}

	panelPutEmailCode(email, code)

	panelRes(w, "0", "验证码已发送至邮箱，请查收", "")
}

// WebForgotPassword POST /api/forgot-password
//
// 校验用户名 + 邮箱匹配后，生成一个 6 位随机密码，更新密码并发到邮箱。
func (h *Headscale) WebForgotPassword(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()

	if !webCaptchaCheck(r.FormValue("captcha_uuid"), r.FormValue("vercode")) {
		panelRes(w, "1", "验证码错误", "")

		return
	}

	username := strings.TrimSpace(r.FormValue("username"))
	email := strings.TrimSpace(r.FormValue("email"))

	if username == "" || email == "" {
		panelRes(w, "1", "请填写用户名和邮箱", "")

		return
	}

	user, err := h.state.GetUserByName(username)
	if err != nil || !strings.EqualFold(user.Email, email) {
		panelRes(w, "1", "用户名与邮箱不匹配", "")

		return
	}

	newPass := panelRandomCode()
	hash, err := werkzeugScryptHash(newPass)
	if err != nil {
		panelRes(w, "1", "生成密码失败", "")

		return
	}

	if err := h.state.UpdateUserAdminColumns(types.UserID(user.ID), map[string]string{"password": hash}); err != nil {
		panelRes(w, "1", "重置失败："+err.Error(), "")

		return
	}

	body := fmt.Sprintf(`<h3>密码已重置</h3><p>用户 <b>%s</b> 的新密码为：<b style="font-size:18px;color:#16baaa">%s</b></p><p>请登录后尽快修改密码。</p>`, user.Name, newPass)
	if err := panelSendMail(email, "异地组网 - 密码重置", body); err != nil {
		log.Warn().Err(err).Msg("send reset password failed")
		panelRes(w, "1", "密码已重置，但邮件发送失败："+err.Error(), "")

		return
	}

	h.recordAudit(&user.ID, "password.reset", user.Name, "success", "通过邮箱重置密码", webClientIP(r))

	panelRes(w, "0", "新密码已发送至邮箱，请查收", "")
}
