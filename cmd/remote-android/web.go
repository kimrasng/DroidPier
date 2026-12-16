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
  remote-android web init-admin USER [--state-dir PATH]
  remote-android web reset-admin USER [--state-dir PATH]
  remote-android web serve [--listen 127.0.0.1:8080]... [--public-url URL] [--release-dir PATH]
                           [--ssh-target home-server] [--state-dir PATH]
  remote-android web sshd-setup --listen TAILSCALE-IP:2222 [--sshd PATH] [--state-dir PATH]

--listen은 여러 번 지정할 수 있습니다. 루프백 외에는 Tailscale 주소(100.64.0.0/10)만 허용합니다.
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
		if len(args) < 2 {
			return fmt.Errorf("usage: remote-android web %s USER [--state-dir PATH]", args[0])
		}
		if err := parseFlags(flags, args[2:]); err != nil {
			return err
		}
		// The generated password is displayed once on the operator's terminal.
		if file, ok := out.(*os.File); !ok || !term.IsTerminal(int(file.Fd())) {
			return fmt.Errorf("관리자 비밀번호를 표시할 대화형 터미널이 필요합니다")
		}
		password, err := web.AdminPassword(*stateDir, args[1], args[0] == "reset-admin")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "관리자: %s\n초기 비밀번호: %s\n로그인 후 내 계정에서 비밀번호를 변경하세요.\n", args[1], password)
		return err
	case "serve":
		var listen listenFlag
		flags.Var(&listen, "listen", "웹 콘솔 주소 (루프백 또는 Tailscale, 여러 번 지정 가능)")
		publicURL := flags.String("public-url", "", "노트북 설치 명령에 넣을 웹 콘솔 주소 (예: http://100.64.0.10:8080)")
		releaseDir := flags.String("release-dir", "", "노트북용 remote-android 실행 파일 디렉터리 (기본: STATE-DIR/releases)")
		sshTarget := flags.String("ssh-target", "home-server", "개발 PC의 기기 연결용 SSH 별칭")
		if err := parseFlags(flags, args[1:]); err != nil {
			return err
		}
		return web.Serve(ctx, web.Config{
			Listen: listen, StateDir: *stateDir, SSHTarget: *sshTarget, PublicURL: *publicURL, ReleaseDir: *releaseDir,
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
