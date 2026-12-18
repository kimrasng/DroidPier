package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"droidpier/internal/web"
	"golang.org/x/term"
)

const webHelp = `웹 관리 콘솔:
  remote-android web init-admin [NAME] [--listen ADDR | --public-url URL] [--print-link] [--state-dir PATH]
  remote-android web reset-admin USER [--listen ADDR | --public-url URL] [--print-link] [--state-dir PATH]
  remote-android web serve [--listen 127.0.0.1:8080]... [--public-url URL] [--release-dir PATH]
                           [--ssh-target home-server] [--state-dir PATH]
                           [--smtp-host HOST --smtp-from ADDR [--smtp-port 587] [--smtp-tls starttls|tls]
                            [--smtp-user USER] [--smtp-password-file PATH] [--smtp-ca-file PATH]]
  remote-android web sshd-setup --listen TAILSCALE-IP:2222 [--sshd PATH] [--state-dir PATH]

init-admin은 첫 관리자가 사용자 이름과 비밀번호를 정할 1회용 설정 링크(24시간)를,
reset-admin은 관리자 비밀번호 재설정 링크(24시간)를 출력합니다. 링크 주소는 --public-url,
없으면 --listen(기본 127.0.0.1:8080)으로 만듭니다. 실행 중인 웹 콘솔은 먼저 종료하세요.
--listen은 여러 번 지정할 수 있습니다. 루프백 외에는 Tailscale 주소(100.64.0.0/10)만 허용합니다.
SMTP 비밀번호는 DROIDPIER_SMTP_PASSWORD 환경 변수나 권한 600인 --smtp-password-file로만 받습니다.
sshd-setup은 노트북 설치 명령이 쓰는 제한된 SSH 서버(ADB 포워딩 전용)를 사용자 서비스로 등록합니다.
`

type listenFlag []string

func (l *listenFlag) String() string { return strings.Join(*l, ",") }
func (l *listenFlag) Set(value string) error {
	*l = append(*l, value)
	return nil
}

func runWeb(ctx context.Context, args []string, out, stderr io.Writer) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		_, err := io.WriteString(out, webHelp)
		return err
	}
	dir, err := web.DefaultStateDir()
	if err != nil {
		return err
	}
	flags := flag.NewFlagSet("web "+args[0], flag.ContinueOnError)
	flags.SetOutput(stderr)
	stateDir := flags.String("state-dir", dir, "웹 데이터베이스 디렉터리")
	switch args[0] {
	case "init-admin", "reset-admin":
		rest, name := args[1:], ""
		if len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
			name, rest = rest[0], rest[1:]
		}
		if args[0] == "reset-admin" && name == "" {
			return fmt.Errorf("usage: remote-android web reset-admin USER [--listen ADDR | --public-url URL] [--print-link] [--state-dir PATH]")
		}
		listen := flags.String("listen", "127.0.0.1:8080", "링크에 쓸 웹 콘솔 주소")
		publicURL := flags.String("public-url", "", "링크에 쓸 웹 콘솔 공개 주소")
		printLink := flags.Bool("print-link", false, "터미널이 아니어도 링크를 출력")
		if err := parseFlags(flags, rest); err != nil {
			return err
		}
		// The link grants an administrator account; show it only to the operator unless asked.
		if file, ok := out.(*os.File); !*printLink && (!ok || !term.IsTerminal(int(file.Fd()))) {
			return fmt.Errorf("링크를 표시할 대화형 터미널이 필요합니다. 스크립트에서는 --print-link를 지정하세요")
		}
		base, err := web.LinkBase(*listen, *publicURL)
		if err != nil {
			return err
		}
		if args[0] == "init-admin" {
			link, expires, err := web.SetupLink(*stateDir, base, name)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(out, "초기 관리자 설정 링크 (%s까지 한 번 사용할 수 있습니다):\n%s\n\n웹 콘솔을 실행(remote-android web serve)한 뒤 브라우저에서 열어 사용자 이름과 비밀번호를 정하세요.\n", expires.Format("2006-01-02 15:04 MST"), link)
			return err
		}
		link, expires, err := web.ResetLink(*stateDir, base, name)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "%s 비밀번호 재설정 링크 (%s까지 한 번 사용할 수 있습니다):\n%s\n\n웹 콘솔을 실행한 뒤 브라우저에서 열어 새 비밀번호를 정하세요. 기존 세션은 모두 종료됩니다.\n", name, expires.Format("2006-01-02 15:04 MST"), link)
		return err
	case "serve":
		var listen listenFlag
		flags.Var(&listen, "listen", "웹 콘솔 주소 (루프백 또는 Tailscale, 여러 번 지정 가능)")
		publicURL := flags.String("public-url", "", "노트북 설치 명령에 넣을 웹 콘솔 주소 (예: http://100.64.0.10:8080)")
		releaseDir := flags.String("release-dir", "", "노트북용 remote-android 실행 파일 디렉터리 (기본: STATE-DIR/releases)")
		sshTarget := flags.String("ssh-target", "home-server", "개발 PC의 기기 연결용 SSH 별칭")
		var mail web.MailConfig
		flags.StringVar(&mail.Host, "smtp-host", "", "초대·재설정 메일용 SMTP 서버")
		flags.IntVar(&mail.Port, "smtp-port", 0, "SMTP 포트 (기본 587, --smtp-tls tls이면 465)")
		flags.StringVar(&mail.TLS, "smtp-tls", "", "starttls 또는 tls")
		flags.StringVar(&mail.User, "smtp-user", "", "SMTP 사용자")
		flags.StringVar(&mail.From, "smtp-from", "", "보내는 사람 주소")
		flags.StringVar(&mail.PasswordFile, "smtp-password-file", "", "SMTP 비밀번호 파일 (권한 600)")
		flags.StringVar(&mail.CAFile, "smtp-ca-file", "", "SMTP 서버 인증서를 검증할 PEM CA 파일")
		if err := parseFlags(flags, args[1:]); err != nil {
			return err
		}
		return web.Serve(ctx, web.Config{
			Listen: listen, StateDir: *stateDir, SSHTarget: *sshTarget, PublicURL: *publicURL, ReleaseDir: *releaseDir, Mail: mail,
		}, out)
	case "sshd-setup":
		listen := flags.String("listen", "", "제한된 SSH 서버 주소 (예: 100.64.0.10:2222)")
		sshd := flags.String("sshd", "", "OpenSSH sshd 실행 파일 경로")
		if err := parseFlags(flags, args[1:]); err != nil {
			return err
		}
		if *listen == "" {
			return fmt.Errorf("usage: remote-android web sshd-setup --listen TAILSCALE-IP:2222 [--sshd PATH] [--state-dir PATH]")
		}
		return web.SetupSSHD(ctx, *stateDir, *listen, *sshd, out)
	default:
		return fmt.Errorf("unknown web command %q; use remote-android web --help", args[0])
	}
}
