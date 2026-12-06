package client

import (
	"context"
	"fmt"
	"io"
	"net"
	"testing"
)

func TestSSHReadinessRequiresForwardAndClientLoop(t *testing.T) {
	log := &sshLog{localEndpoint: "127.0.0.1:16001", ready: make(chan struct{})}
	_, _ = io.WriteString(log, "debug1: Entering interactive session.\r\n")
	_, _ = io.WriteString(log, "debug1: Local connections to 127.0.0.1:16001 forwarded ")
	_, _ = io.WriteString(log, "to remote address 127.0.0.1:5555\r\n")
	select {
	case <-log.ready:
		t.Fatal("a pre-bind message marked the tunnel ready")
	default:
	}
	_, _ = io.WriteString(log, "debug1: Entering interactive session.\r\n")
	select {
	case <-log.ready:
	default:
		t.Fatal("a successfully initialized listener was not marked ready")
	}
}

func TestSSHPortCollisionNeverBecomesReady(t *testing.T) {
	log := &sshLog{localEndpoint: "127.0.0.1:16001", ready: make(chan struct{})}
	_, _ = io.WriteString(log, "debug1: Local connections to 127.0.0.1:16001 forwarded to remote address 127.0.0.1:5555\n")
	_, _ = io.WriteString(log, "bind [127.0.0.1]:16001: Address already in use\nCould not request local forwarding.\n")
	message, occupied := log.diagnostic()
	if !occupied || message != "Could not request local forwarding." {
		t.Fatalf("incorrect collision diagnosis: %q, %v", message, occupied)
	}
	select {
	case <-log.ready:
		t.Fatal("another process's port must not be treated as ready")
	default:
	}
}

func TestADBVersionProbeUsesReadOnlyRequest(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	serverDone := make(chan error, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			serverDone <- err
			return
		}
		defer conn.Close()
		var request [16]byte
		if _, err := io.ReadFull(conn, request[:]); err != nil {
			serverDone <- err
			return
		}
		if string(request[:]) != "000chost:version" {
			serverDone <- fmt.Errorf("unexpected request %q", request[:])
			return
		}
		_, err = io.WriteString(conn, "OKAY00040029")
		serverDone <- err
	}()

	running, version, err := readADBServerVersion(context.Background(), ln.Addr().String())
	if err != nil || !running || version != 41 {
		t.Fatalf("running=%t version=%d err=%v", running, version, err)
	}
	if err := <-serverDone; err != nil {
		t.Fatal(err)
	}
}
