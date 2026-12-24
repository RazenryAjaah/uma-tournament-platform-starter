package redis

import (
	"bufio"
	"context"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

func startMockRedis(t *testing.T, expectedPassword string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen mock redis: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go handleMockConn(conn, expectedPassword)
		}
	}()

	return ln.Addr().String()
}

func handleMockConn(conn net.Conn, expectedPassword string) {
	defer func() { _ = conn.Close() }()
	reader := bufio.NewReader(conn)
	authed := expectedPassword == ""

	for {
		args, err := readRESPCommand(reader)
		if err != nil {
			return
		}
		if len(args) == 0 {
			return
		}
		switch strings.ToUpper(args[0]) {
		case "AUTH":
			if len(args) == 2 && args[1] == expectedPassword {
				authed = true
				_, _ = conn.Write([]byte("+OK\r\n"))
			} else {
				_, _ = conn.Write([]byte("-WRONGPASS invalid username-password pair\r\n"))
			}
		case "PING":
			if !authed {
				_, _ = conn.Write([]byte("-NOAUTH Authentication required.\r\n"))
			} else {
				_, _ = conn.Write([]byte("+PONG\r\n"))
			}
		default:
			_, _ = conn.Write([]byte("-ERR unknown command\r\n"))
		}
	}
}

func readRESPCommand(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	if !strings.HasPrefix(line, "*") {
		return nil, io.ErrUnexpectedEOF
	}
	count, err := strconv.Atoi(line[1:])
	if err != nil {
		return nil, err
	}
	args := make([]string, 0, count)
	for range count {
		lenLine, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		lenLine = strings.TrimRight(lenLine, "\r\n")
		n, err := strconv.Atoi(lenLine[1:])
		if err != nil {
			return nil, err
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		args = append(args, string(buf[:n]))
	}
	return args, nil
}

func TestPingWithoutAuth(t *testing.T) {
	addr := startMockRedis(t, "")
	client := New(addr, "")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := client.Ping(ctx); err != nil {
		t.Fatalf("expected ping success, got %v", err)
	}
}

func TestPingWithAuth(t *testing.T) {
	addr := startMockRedis(t, "s3cr3t-pass!")
	client := New(addr, "s3cr3t-pass!")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := client.Ping(ctx); err != nil {
		t.Fatalf("expected authenticated ping success, got %v", err)
	}
}

func TestPingWrongPasswordDoesNotLeakSecret(t *testing.T) {
	addr := startMockRedis(t, "expected-password")
	client := New(addr, "wrong-secret-token")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err := client.Ping(ctx)
	if err == nil {
		t.Fatal("expected auth failure")
	}
	if strings.Contains(err.Error(), "wrong-secret-token") {
		t.Fatalf("error leaked password: %v", err)
	}
}
