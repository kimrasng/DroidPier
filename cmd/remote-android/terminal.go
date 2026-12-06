package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"golang.org/x/term"
)

func readPairingCode(ctx context.Context, in *os.File, prompt io.Writer) ([]byte, error) {
	fd := int(in.Fd())
	if !term.IsTerminal(fd) {
		return nil, fmt.Errorf("pairing requires an interactive terminal for hidden code entry")
	}
	fmt.Fprint(prompt, "Six-digit pairing code (hidden): ")
	state, err := term.MakeRaw(fd)
	if err != nil {
		fmt.Fprintln(prompt)
		return nil, fmt.Errorf("hide pairing input: %w", err)
	}
	defer func() {
		_ = term.Restore(fd, state)
		fmt.Fprintln(prompt)
	}()

	type result struct {
		code []byte
		err  error
	}
	response := make(chan result, 1)
	go func() {
		code, err := readCode(in)
		response <- result{code: code, err: err}
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case value := <-response:
		return value.code, value.err
	}
}

func readCode(in io.Reader) ([]byte, error) {
	code := make([]byte, 0, 6)
	extra := 0
	var b [1]byte
	for {
		if _, err := io.ReadFull(in, b[:]); err != nil {
			clear(code)
			return nil, fmt.Errorf("read pairing code: %w", err)
		}
		switch b[0] {
		case '\r', '\n':
			if extra > 0 {
				clear(code)
				return nil, fmt.Errorf("enter the six-digit code from the phone's pairing screen")
			}
			return code, nil
		case 3, 4, 27: // Ctrl+C, Ctrl+D, or Escape.
			clear(code)
			return nil, fmt.Errorf("pairing cancelled")
		case 8, 127:
			if extra > 0 {
				extra--
			} else if len(code) != 0 {
				code[len(code)-1] = 0
				code = code[:len(code)-1]
			}
		default:
			if len(code) < cap(code) {
				code = append(code, b[0])
			} else {
				extra++
			}
		}
	}
}
