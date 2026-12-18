package web

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"io"
	"log"
	"math/big"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"droidpier/internal/host"
)

type receivedMail struct {
	auth, from, to string
	message        *mail.Message
	body           string
}

// fakeSMTP is a minimal SMTP server that offers STARTTLS (when enabled) and
// only accepts AUTH PLAIN over TLS.
type fakeSMTP struct {
	addr, caFile string
	mu           sync.Mutex
	received     []receivedMail
}

func selfSigned(t *testing.T) (tls.Certificate, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "fake smtp"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func startFakeSMTP(t *testing.T, offerTLS bool) *fakeSMTP {
	t.Helper()
	cert, caPEM := selfSigned(t)
	f := &fakeSMTP{caFile: filepath.Join(t.TempDir(), "ca.pem")}
	if err := os.WriteFile(f.caFile, caPEM, 0600); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	f.addr = ln.Addr().String()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(conn, &tls.Config{Certificates: []tls.Certificate{cert}}, offerTLS)
		}
	}()
	return f
}

func (f *fakeSMTP) serve(conn net.Conn, config *tls.Config, offerTLS bool) {
	defer conn.Close()
	tp := textproto.NewConn(conn)
	secure := false
	var got receivedMail
	_ = tp.PrintfLine("220 fake ESMTP")
	for {
		line, err := tp.ReadLine()
		if err != nil {
			return
		}
		verb, arg, _ := strings.Cut(line, " ")
		switch strings.ToUpper(verb) {
		case "EHLO", "HELO":
			extensions := []string{"fake"}
			if offerTLS && !secure {
				extensions = append(extensions, "STARTTLS")
			}
			if secure {
				extensions = append(extensions, "AUTH PLAIN")
			}
			for i, e := range extensions {
				sep := "-"
				if i == len(extensions)-1 {
					sep = " "
				}
				_ = tp.PrintfLine("250%s%s", sep, e)
			}
		case "STARTTLS":
			_ = tp.PrintfLine("220 ready")
			tlsConn := tls.Server(conn, config)
			if tlsConn.Handshake() != nil {
				return
			}
			conn, secure = tlsConn, true
			tp = textproto.NewConn(conn)
		case "AUTH":
			if !secure {
				_ = tp.PrintfLine("538 encryption required")
				continue
			}
			got.auth = arg
			_ = tp.PrintfLine("235 ok")
		case "MAIL":
			got.from = arg
			_ = tp.PrintfLine("250 ok")
		case "RCPT":
			got.to = arg
			_ = tp.PrintfLine("250 ok")
		case "DATA":
			_ = tp.PrintfLine("354 go")
			data, err := tp.ReadDotBytes()
			if err != nil {
				return
			}
			got.message, _ = mail.ReadMessage(strings.NewReader(string(data)))
			got.body = decodeBody(got.message)
			f.mu.Lock()
			f.received = append(f.received, got)
			f.mu.Unlock()
			_ = tp.PrintfLine("250 queued")
		case "QUIT":
			_ = tp.PrintfLine("221 bye")
			return
		default:
			_ = tp.PrintfLine("250 ok")
		}
	}
}

func decodeBody(m *mail.Message) string {
	if m == nil {
		return ""
	}
	_, params, _ := mime.ParseMediaType(m.Header.Get("Content-Type"))
	reader := multipart.NewReader(m.Body, params["boundary"])
	var text strings.Builder
	for {
		part, err := reader.NextPart()
		if err != nil {
			break
		}
		data, _ := io.ReadAll(base64.NewDecoder(base64.StdEncoding, bufio.NewReader(part)))
		text.Write(data)
	}
	return text.String()
}

func (f *fakeSMTP) messages() []receivedMail {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]receivedMail(nil), f.received...)
}

func mailConsole(t *testing.T, cfg MailConfig) (*server, string, string) {
	t.Helper()
	dir := t.TempDir()
	password := seedAdmin(t, dir)
	st, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.db.Close() })
	ctx, cancel := context.WithCancel(context.Background())
	s, err := newServer(ctx, st, &fakeHost{avds: map[string]host.AVD{}}, Config{SSHTarget: "test-server", StateDir: dir, Mail: cfg}, log.New(io.Discard, "", 0))
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	h := httptest.NewServer(s.router())
	t.Cleanup(func() {
		cancel()
		h.Close()
	})
	return s, h.URL, password
}

func smtpConfig(f *fakeSMTP) MailConfig {
	host, port, _ := net.SplitHostPort(f.addr)
	cfg := MailConfig{Host: host, From: "droidpier@example.com", User: "relay", CAFile: f.caFile, TLS: "starttls"}
	cfg.Port = mustAtoi(port)
	return cfg
}

func mustAtoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func TestInviteAndResetMailOverSTARTTLS(t *testing.T) {
	f := startFakeSMTP(t, true)
	t.Setenv("DROIDPIER_SMTP_PASSWORD", "relay-secret")
	_, base, password := mailConsole(t, smtpConfig(f))
	admin := openBrowser(t, base)
	admin.login("admin", password)
	if page := admin.dashboard(); !page.Mail || page.MailHelp != "" {
		t.Fatal("configured SMTP must be reported to the UI")
	}
	admin.post("/invites/create", url.Values{"role": {"member"}, "ttl": {"72h"}, "email": {"dana@example.com"}, "name": {"다나"}}, http.StatusSeeOther)
	link := admin.dashboard().Link
	if link == nil || !link.Mailed || link.MailError != "" {
		t.Fatalf("invite mail was not sent: %+v", link)
	}
	messages := f.messages()
	if len(messages) != 1 {
		t.Fatalf("got %d messages", len(messages))
	}
	m := messages[0]
	subject, _ := new(mime.WordDecoder).DecodeHeader(m.message.Header.Get("Subject"))
	auth, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(m.auth, "PLAIN "))
	if m.to != "TO:<dana@example.com>" || !strings.Contains(subject, "초대") || !strings.Contains(m.body, link.URL) ||
		!strings.Contains(m.body, "가입하기") || string(auth) != "\x00relay\x00relay-secret" {
		t.Fatalf("unexpected invite mail: to=%s subject=%s auth=%q body=%s", m.to, subject, auth, m.body)
	}

	c := admin.dashboard().Invites
	admin.post("/invites/resend", url.Values{"id": {c[0].ID}}, http.StatusSeeOther)
	resent := admin.dashboard().Link
	if resent == nil || resent.URL == link.URL || !resent.Mailed || len(f.messages()) != 2 {
		t.Fatalf("resend must mail a new link: %+v", resent)
	}
	old, _ := url.Parse(link.URL)
	openBrowser(t, base).request("GET", old.Path, nil, http.StatusNotFound)

	member := admin.addMember("min", "min", "")
	member.csrf = member.dashboard().CSRF
	member.post("/account/email", url.Values{"email": {"min@example.com"}}, http.StatusSeeOther)
	admin.post("/users/reset", url.Values{"username": {"min"}}, http.StatusSeeOther)
	reset := admin.dashboard().Link
	last := f.messages()[len(f.messages())-1]
	if reset == nil || !reset.Mailed || last.to != "TO:<min@example.com>" || !strings.Contains(last.body, reset.URL) {
		t.Fatalf("reset mail was not sent: %+v", reset)
	}
}

func TestMailRequiresTLSAndPrivatePasswordFile(t *testing.T) {
	plain := startFakeSMTP(t, false)
	_, base, password := mailConsole(t, MailConfig{Host: "127.0.0.1", Port: mustAtoi(strings.Split(plain.addr, ":")[1]), From: "droidpier@example.com", CAFile: plain.caFile})
	admin := openBrowser(t, base)
	admin.login("admin", password)
	admin.post("/invites/create", url.Values{"role": {"member"}, "ttl": {"24h"}, "email": {"dana@example.com"}}, http.StatusSeeOther)
	link := admin.dashboard().Link
	if link == nil || link.Mailed || !strings.Contains(link.MailError, "STARTTLS") || len(plain.messages()) != 0 {
		t.Fatalf("a server without STARTTLS must not receive mail, and the link must remain: %+v", link)
	}

	secret := filepath.Join(t.TempDir(), "smtp-password")
	if err := os.WriteFile(secret, []byte("pw\n"), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := MailConfig{Host: "smtp.example.com", From: "droidpier@example.com", User: "relay", PasswordFile: secret}
	if _, err := newMailer(cfg); err == nil && os.PathSeparator == '/' {
		t.Fatal("a world-readable password file must be rejected")
	}
	if err := os.Chmod(secret, 0600); err != nil {
		t.Fatal(err)
	}
	m, err := newMailer(cfg)
	if err != nil || m.password != "pw" || m.port != 587 || m.implicit {
		t.Fatalf("mailer: %+v %v", m, err)
	}
	for _, bad := range []MailConfig{
		{Host: "smtp.example.com", From: "droidpier@example.com", TLS: "none"},
		{Host: "smtp.example.com", From: "droidpier@example.com", User: "relay"},
		{From: "droidpier@example.com"},
	} {
		t.Setenv("DROIDPIER_SMTP_PASSWORD", "")
		if _, err := newMailer(bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	if m, err := newMailer(MailConfig{Host: "smtp.example.com", From: "a@example.com", Port: 465}); err != nil || !m.implicit {
		t.Fatalf("port 465 must use implicit TLS: %v", err)
	}
}

func TestMailMessageRejectsHeaderInjection(t *testing.T) {
	m := &mailer{from: mail.Address{Address: "droidpier@example.com"}}
	if _, err := m.message("a@example.com\r\nBcc: x@example.com", "s", "t", "h"); err == nil {
		t.Fatal("header injection must be rejected")
	}
	if _, ok := validEmail("a@example.com\r\nBcc: x@example.com"); ok {
		t.Fatal("invalid address accepted")
	}
	for i := range 10 {
		if !m.allow(time.Unix(int64(i), 0)) {
			t.Fatal("first ten messages must be allowed")
		}
	}
	if m.allow(time.Unix(10, 0)) {
		t.Fatal("mail sending must be rate limited")
	}
}
