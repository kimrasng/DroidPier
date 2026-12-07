package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	"droidpier/internal/web"
	"golang.org/x/term"
)

const webHelp = `웹 관리 콘솔:
  remote-android web init-admin USER [--state-dir PATH]
  remote-android web reset-admin USER [--state-dir PATH]
  remote-android web serve [--listen 127.0.0.1:8080] [--ssh-target home-server] [--state-dir PATH]
`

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
		listen := flags.String("listen", "127.0.0.1:8080", "웹 콘솔 루프백 주소")
		sshTarget := flags.String("ssh-target", "home-server", "개발 PC의 기기 연결용 SSH 별칭")
		if err := parseFlags(flags, args[1:]); err != nil {
			return err
		}
		return web.Serve(ctx, *listen, *stateDir, *sshTarget, out)
	default:
		return fmt.Errorf("unknown web command %q; use remote-android web --help", args[0])
	}
}
