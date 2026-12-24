package redis

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// Client is a lightweight, zero-dependency Redis readiness probe using RESP2.
// A full Redis client will be introduced only when cache, pub/sub, or rate limiting is implemented.
type Client struct {
	addr     string
	password string
}

// New constructs a Redis readiness probe client.
func New(addr, password string) *Client {
	return &Client{
		addr:     strings.TrimSpace(addr),
		password: password,
	}
}

// Ping verifies TCP reachability, optional password authentication, and PING/PONG response.
func (c *Client) Ping(ctx context.Context) error {
	if c == nil || c.addr == "" {
		return errors.New("redis address is not configured")
	}

	dialer := net.Dialer{Timeout: 2 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", c.addr)
	if err != nil {
		return fmt.Errorf("dial redis: %w", err)
	}
	defer func() { _ = conn.Close() }()

	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(2 * time.Second)
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return fmt.Errorf("set redis deadline: %w", err)
	}

	reader := bufio.NewReader(conn)

	if c.password != "" {
		if err := writeRESPCommand(conn, "AUTH", c.password); err != nil {
			return fmt.Errorf("send redis auth: %w", err)
		}
		reply, err := readSimpleReply(reader)
		if err != nil {
			return fmt.Errorf("read redis auth reply: %w", err)
		}
		if reply != "+OK" {
			return errors.New("redis auth failed")
		}
	}

	if err := writeRESPCommand(conn, "PING"); err != nil {
		return fmt.Errorf("send redis ping: %w", err)
	}
	reply, err := readSimpleReply(reader)
	if err != nil {
		return fmt.Errorf("read redis ping reply: %w", err)
	}
	if reply != "+PONG" {
		return fmt.Errorf("unexpected redis ping reply: %q", reply)
	}

	return nil
}

func writeRESPCommand(conn net.Conn, args ...string) error {
	var b strings.Builder
	b.WriteByte('*')
	b.WriteString(strconv.Itoa(len(args)))
	b.WriteString("\r\n")
	for _, arg := range args {
		b.WriteByte('$')
		b.WriteString(strconv.Itoa(len(arg)))
		b.WriteString("\r\n")
		b.WriteString(arg)
		b.WriteString("\r\n")
	}
	_, err := conn.Write([]byte(b.String()))
	return err
}

func readSimpleReply(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}
