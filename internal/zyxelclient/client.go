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
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// hostLocks serializes all SSH/SFTP operations per device address so two
// Terraform resources (or an acceptance-test restore racing an apply) cannot
// interleave GetConfig/PutConfig against the same switch.
var hostLocks sync.Map // map[string]*sync.Mutex

func lockFor(addr string) *sync.Mutex {
	v, _ := hostLocks.LoadOrStore(addr, &sync.Mutex{})
	return v.(*sync.Mutex)
}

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
	mu := lockFor(c.cfg.addr())
	mu.Lock()
	defer mu.Unlock()
	return c.getConfig()
}

func (c *Client) getConfig() ([]byte, error) {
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
// Writes are refused if they would drop VLAN 1, drop the VLAN 1 L3
// interface, or disable SSH -- those changes can isolate the switch from
// this provider and from the rest of the LAN. This client never touches
// firmware slots (ras-0 / ras-1); only the `config` file is written.
//
// The device is known to reset the SSH connection abruptly at session
// teardown even after a fully successful write, so only errors from the
// write itself are treated as fatal here -- errors from closing the file
// or the connection afterward are deliberately ignored.
func (c *Client) PutConfig(data []byte) error {
	mu := lockFor(c.cfg.addr())
	mu.Lock()
	defer mu.Unlock()

	current, err := c.getConfig()
	if err != nil {
		return fmt.Errorf("read current config before write: %w", err)
	}
	if err := validateConfigWrite(current, data); err != nil {
		return err
	}
	return c.putConfig(data)
}

func (c *Client) putConfig(data []byte) error {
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

// UpdateConfig reads the live config, applies mutate, refuses unsafe
// results, writes, and re-reads so the caller sees what the switch
// actually stored after re-serialization. A no-op mutate skips the write.
func (c *Client) UpdateConfig(mutate func([]byte) ([]byte, error)) ([]byte, error) {
	mu := lockFor(c.cfg.addr())
	mu.Lock()
	defer mu.Unlock()

	current, err := c.getConfig()
	if err != nil {
		return nil, err
	}

	next, err := mutate(current)
	if err != nil {
		return nil, err
	}
	if string(current) == string(next) {
		return current, nil
	}
	if err := validateConfigWrite(current, next); err != nil {
		return nil, err
	}
	if err := c.putConfig(next); err != nil {
		return nil, err
	}

	confirmed, err := c.getConfig()
	if err != nil {
		return nil, fmt.Errorf("write succeeded but re-read failed (device may have the new config): %w", err)
	}
	return confirmed, nil
}
