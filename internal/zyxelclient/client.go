// Package zyxelclient talks directly to a Zyxel XMG1915-family switch over
// SSH (for read-only diagnostic `show` commands) and SFTP (for reading and
// writing the switch's plain-text `config` file). See ZYXEL_CLI_OVERVIEW.md
// at the repo root for how these behaviors were discovered and validated
// against a live device.
package zyxelclient

import (
	"fmt"
	"io"
	"net"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// DeviceConfig holds the connection details for a single managed switch, as
// configured in one `device {}` block of the provider schema.
type DeviceConfig struct {
	Name     string
	Host     string
	Port     int64
	Username string
	Password string
}

func (c DeviceConfig) addr() string {
	port := c.Port
	if port == 0 {
		port = 22
	}
	return net.JoinHostPort(c.Host, fmt.Sprintf("%d", port))
}

// Client is a thin wrapper around one device's SSH connection. A new
// ssh.Client is dialed for each operation rather than held open, since the
// device is known to reset the connection at the end of every session
// regardless of whether the operation succeeded (see
// ZYXEL_CLI_OVERVIEW.md §5) -- there is no benefit to keeping a persistent
// connection alive across calls given that behavior.
type Client struct {
	cfg DeviceConfig
}

// NewClient returns a Client for the given device. It does not connect
// immediately; connections are established lazily per-operation.
func NewClient(cfg DeviceConfig) *Client {
	return &Client{cfg: cfg}
}

func (c *Client) sshConfig() *ssh.ClientConfig {
	return &ssh.ClientConfig{
		User:            c.cfg.Username,
		Auth:            []ssh.AuthMethod{ssh.Password(c.cfg.Password)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // lab/home-network device with no CA-issued host key; revisit if this ever targets untrusted networks
		Timeout:         10 * time.Second,
	}
}

func (c *Client) dial() (*ssh.Client, error) {
	conn, err := ssh.Dial("tcp", c.cfg.addr(), c.sshConfig())
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", c.cfg.addr(), err)
	}
	return conn, nil
}

// GetConfig downloads the switch's active plain-text configuration (the
// `config` file over SFTP). This is confirmed to be exactly the
// currently-active saved slot, not a separate staging file.
func (c *Client) GetConfig() ([]byte, error) {
	conn, err := c.dial()
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()

	sc, err := sftp.NewClient(conn)
	if err != nil {
		return nil, fmt.Errorf("open sftp session: %w", err)
	}
	defer func() { _ = sc.Close() }()

	f, err := sc.Open("config")
	if err != nil {
		return nil, fmt.Errorf("open remote config: %w", err)
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("read remote config: %w", err)
	}
	return data, nil
}

// PutConfig uploads a full replacement plain-text configuration via SFTP.
// The switch re-parses and re-serializes on write rather than storing the
// bytes verbatim -- callers must re-fetch with GetConfig afterward and
// check specific directives, not assume a byte-identical round trip (see
// ZYXEL_CLI_OVERVIEW.md §5).
//
// The device is known to reset the SSH connection abruptly at session
// teardown even after a fully successful write, so only errors from the
// write itself are treated as fatal here -- errors from closing the file
// or the connection afterward are deliberately ignored.
func (c *Client) PutConfig(data []byte) error {
	conn, err := c.dial()
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()

	sc, err := sftp.NewClient(conn)
	if err != nil {
		return fmt.Errorf("open sftp session: %w", err)
	}
	defer func() { _ = sc.Close() }()

	f, err := sc.Create("config")
	if err != nil {
		return fmt.Errorf("open remote config for write: %w", err)
	}

	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return fmt.Errorf("write remote config: %w", err)
	}
	_ = f.Close() // benign teardown error expected here; success is verified by the caller re-reading

	return nil
}
