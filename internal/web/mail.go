package web

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// MailConfig configures the optional SMTP relay for invite and reset links.
// The password comes from DROIDPIER_SMTP_PASSWORD or PasswordFile, never a flag.
type MailConfig struct {
	Host, User, From string
	Port             int
	// TLS is "starttls" or "tls" (implicit); plaintext SMTP is refused.
	TLS          string
	PasswordFile string
	CAFile       string
}

type mailer struct {
	host, user, password string
	port                 int
	from                 mail.Address
	implicit             bool
	roots                *x509.CertPool
	mu                   sync.Mutex
	sends                []time.Time
}

func newMailer(cfg MailConfig) (*mailer, error) {
	if cfg.Host == "" {
		if cfg.User != "" || cfg.From != "" || cfg.PasswordFile != "" || cfg.CAFile != "" {
			return nil, errors.New("메일을 보내려면 --smtp-host를 지정하세요.")
		}
		return nil, nil
	}
	from, err := mail.ParseAddress(cfg.From)
	if err != nil {
		return nil, errors.New("--smtp-from에 보내는 사람 이메일 주소를 지정하세요.")
	}
	m := &mailer{host: cfg.Host, user: cfg.User, port: cfg.Port, from: *from}
	switch cfg.TLS {
	case "tls":
		m.implicit = true
	case "starttls":
	case "":
		m.implicit = cfg.Port == 465
	default:
		return nil, errors.New("--smtp-tls는 starttls 또는 tls여야 합니다. 암호화하지 않은 SMTP는 지원하지 않습니다.")
	}
	if m.port == 0 {
		m.port = 587
		if m.implicit {
			m.port = 465
		}
	}
	if m.port < 1 || m.port > 65535 {
		return nil, errors.New("--smtp-port가 올바르지 않습니다.")
	}
	m.password = os.Getenv("DROIDPIER_SMTP_PASSWORD")
	if cfg.PasswordFile != "" {
		info, err := os.Stat(cfg.PasswordFile)
		if err != nil {
			return nil, fmt.Errorf("SMTP 비밀번호 파일: %w", err)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
			return nil, fmt.Errorf("SMTP 비밀번호 파일 %s를 다른 사용자가 읽을 수 있습니다. chmod 600으로 제한하세요.", cfg.PasswordFile)
		}
		data, err := os.ReadFile(cfg.PasswordFile)
		if err != nil {
			return nil, err
		}
		m.password = strings.TrimRight(string(data), "\r\n")
	}
	if m.user != "" && m.password == "" {
		return nil, errors.New("--smtp-user에는 DROIDPIER_SMTP_PASSWORD 환경 변수나 --smtp-password-file이 필요합니다.")
	}
	if cfg.CAFile != "" {
		pem, err := os.ReadFile(cfg.CAFile)
		if err != nil {
			return nil, fmt.Errorf("SMTP 인증서: %w", err)
		}
		m.roots = x509.NewCertPool()
		if !m.roots.AppendCertsFromPEM(pem) {
			return nil, errors.New("--smtp-ca-file에서 PEM 인증서를 읽지 못했습니다.")
		}
	}
	return m, nil
}

// allow limits outgoing mail to ten messages a minute.
func (m *mailer) allow(now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return allowRate(&m.sends, 10, now)
}

func validEmail(raw string) (string, bool) {
	address, err := mail.ParseAddress(raw)
	if err != nil || address.Name != "" || address.Address != raw || len(raw) > 254 {
		return "", false
	}
	return address.Address, true
}

func (m *mailer) send(ctx context.Context, to, subject, text, html string) error {
	if !m.allow(time.Now()) {
		return errors.New("메일 전송 한도를 넘었습니다. 잠시 후 다시 시도하세요")
	}
	message, err := m.message(to, subject, text, html)
	if err != nil {
		return err
	}
	address := net.JoinHostPort(m.host, strconv.Itoa(m.port))
	tlsConfig := &tls.Config{ServerName: m.host, RootCAs: m.roots, MinVersion: tls.VersionTLS12}
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	var conn net.Conn
	if m.implicit {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: tlsConfig}).DialContext(ctx, "tcp", address)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", address)
	}
	if err != nil {
		return fmt.Errorf("SMTP 서버 연결: %w", err)
	}
	defer conn.Close()
	deadline := time.Now().Add(30 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	c, err := smtp.NewClient(conn, m.host)
	if err != nil {
		return fmt.Errorf("SMTP: %w", err)
	}
	defer c.Close()
	if !m.implicit {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("SMTP 서버가 STARTTLS를 지원하지 않습니다")
		}
		if err := c.StartTLS(tlsConfig); err != nil {
			return fmt.Errorf("SMTP STARTTLS: %w", err)
		}
	}
	if m.user != "" {
		// PlainAuth itself also refuses to send credentials without TLS.
		if err := c.Auth(smtp.PlainAuth("", m.user, m.password, m.host)); err != nil {
			return fmt.Errorf("SMTP 인증: %w", err)
		}
	}
	if err := c.Mail(m.from.Address); err != nil {
		return fmt.Errorf("SMTP 보내는 사람: %w", err)
	}
	if err := c.Rcpt(to); err != nil {
		return fmt.Errorf("SMTP 받는 사람: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("SMTP 본문: %w", err)
	}
	if _, err := w.Write(message); err != nil {
		return fmt.Errorf("SMTP 본문: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("SMTP 본문: %w", err)
	}
	return c.Quit()
}

func base64Lines(b []byte) []byte {
	encoded := base64.StdEncoding.EncodeToString(b)
	var out bytes.Buffer
	for len(encoded) > 76 {
		out.WriteString(encoded[:76] + "\r\n")
		encoded = encoded[76:]
	}
	out.WriteString(encoded + "\r\n")
	return out.Bytes()
}

func (m *mailer) message(to, subject, text, html string) ([]byte, error) {
	if strings.ContainsAny(to+subject, "\r\n") {
		return nil, errors.New("메일 헤더에 줄바꿈을 넣을 수 없습니다")
	}
	var body bytes.Buffer
	parts := multipart.NewWriter(&body)
	for _, part := range []struct{ kind, content string }{{"text/plain", text}, {"text/html", html}} {
		header := textproto.MIMEHeader{}
		header.Set("Content-Type", part.kind+"; charset=UTF-8")
		header.Set("Content-Transfer-Encoding", "base64")
		w, err := parts.CreatePart(header)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(base64Lines([]byte(part.content))); err != nil {
			return nil, err
		}
	}
	if err := parts.Close(); err != nil {
		return nil, err
	}
	domain := m.from.Address[strings.LastIndex(m.from.Address, "@")+1:]
	var out bytes.Buffer
	from := mail.Address{Name: "DroidPier", Address: m.from.Address}
	fmt.Fprintf(&out, "From: %s\r\nTo: <%s>\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%s@%s>\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=%q\r\n\r\n",
		from.String(), to, mime.QEncoding.Encode("utf-8", subject), time.Now().Format(time.RFC1123Z), strings.ToLower(rand.Text()), domain, parts.Boundary())
	out.Write(body.Bytes())
	return out.Bytes(), nil
}

var mailTemplate = template.Must(template.New("mail").Parse(`<!doctype html>
<html lang="ko"><body style="font-family:sans-serif;line-height:1.6;color:#111">
<p>{{.Intro}}</p>
<p><a href="{{.URL}}" style="display:inline-block;padding:10px 16px;border-radius:6px;background:#111;color:#fff;text-decoration:none">{{.Action}}</a></p>
<p style="color:#555;font-size:14px">{{.Expiry}}<br>버튼이 동작하지 않으면 이 주소를 브라우저에 붙여 넣으세요: {{.URL}}</p>
<p style="color:#555;font-size:14px">{{.Footer}}</p>
</body></html>`))

func mailBodies(intro, action, url, expiry, footer string) (string, string, error) {
	text := intro + "\n\n" + action + ": " + url + "\n\n" + expiry + "\n" + footer + "\n"
	var html bytes.Buffer
	err := mailTemplate.Execute(&html, struct{ Intro, Action, URL, Expiry, Footer string }{intro, action, url, expiry, footer})
	return text, html.String(), err
}

func mailTime(t time.Time) string { return t.Format("2006-01-02 15:04 MST") }

func inviteMail(inviter string, admin bool, url string, expires time.Time) (string, string, string, error) {
	role := "멤버"
	if admin {
		role = "관리자"
	}
	subject := "[DroidPier] " + inviter + "님이 웹 콘솔에 초대했습니다"
	text, html, err := mailBodies(
		inviter+"님이 DroidPier 웹 콘솔에 "+role+"로 초대했습니다. 아래 링크에서 사용자 이름과 비밀번호를 정하면 가입이 끝나고, 바로 노트북 연결 방법이 표시됩니다.",
		"가입하기", url, mailTime(expires)+"까지 한 번만 사용할 수 있습니다.",
		"초대를 요청하지 않았다면 이 메일을 무시하세요.")
	return subject, text, html, err
}

func resetMail(username, url string, expires time.Time) (string, string, string, error) {
	subject := "[DroidPier] 비밀번호 재설정 링크"
	text, html, err := mailBodies(
		"관리자가 DroidPier 웹 콘솔 계정 @"+username+"의 비밀번호 재설정 링크를 만들었습니다. 새 비밀번호를 정하면 기존 로그인 세션이 모두 종료됩니다.",
		"비밀번호 재설정", url, mailTime(expires)+"까지 한 번만 사용할 수 있습니다.",
		"요청하지 않았다면 이 메일을 무시하고 관리자에게 알리세요.")
	return subject, text, html, err
}
