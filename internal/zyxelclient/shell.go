package zyxelclient

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// ansiEscape matches terminal control sequences the device emits over the
// PTY session (e.g. `\x1b7` to save cursor position) that aren't part of
// the actual command output.
var ansiEscape = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]|\x1b[0-9A-Za-z]`)

func stripANSI(s string) string {
	return ansiEscape.ReplaceAllString(s, "")
}

// RunShowCommand runs one read-only `show`-family command against the
// device's restricted diagnostic CLI and returns its output.
//
// This drives a real interactive PTY shell session rather than a one-shot
// SSH exec request: a plain `ssh host "show system-information"` was
// confirmed not to work against this firmware (it replies
// `invalid command system-information`, apparently mis-tokenizing the exec
// command string) -- only an interactive session, the same as a human
// typing at the prompt, behaves correctly. Long output is paginated with a
// "-- more --" prompt that must be advanced with a space character; that
// handling lives here so every caller gets it for free.
func (c *Client) RunShowCommand(cmd string) (string, error) {
	conn, err := c.dial()
	if err != nil {
		return "", err
	}
	defer func() { _ = conn.Close() }()

	session, err := conn.NewSession()
	if err != nil {
		return "", fmt.Errorf("open ssh session: %w", err)
	}
	defer func() { _ = session.Close() }()

	modes := ssh.TerminalModes{
		ssh.ECHO:          0,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}
	if err := session.RequestPty("xterm", 80, 200, modes); err != nil {
		return "", fmt.Errorf("request pty: %w", err)
	}

	stdin, err := session.StdinPipe()
	if err != nil {
		return "", fmt.Errorf("stdin pipe: %w", err)
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		return "", fmt.Errorf("stdout pipe: %w", err)
	}

	if err := session.Shell(); err != nil {
		return "", fmt.Errorf("start shell: %w", err)
	}

	chunks := make(chan []byte)
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := stdout.Read(buf)
			if n > 0 {
				out := make([]byte, n)
				copy(out, buf[:n])
				chunks <- out
			}
			if err != nil {
				close(chunks)
				return
			}
		}
	}()

	// Wait for the initial login banner + prompt before sending anything.
	if _, err := readUntilPrompt(chunks, stdin, 15*time.Second); err != nil {
		return "", fmt.Errorf("waiting for initial prompt: %w", err)
	}

	if _, err := fmt.Fprintf(stdin, "%s\r", cmd); err != nil {
		return "", fmt.Errorf("send command: %w", err)
	}

	output, err := readUntilPrompt(chunks, stdin, 15*time.Second)
	if err != nil {
		return "", fmt.Errorf("read command output: %w", err)
	}

	return output, nil
}

const (
	pagerMarker  = "-- more --"
	pagerMarker2 = "--More--"
)

// readUntilPrompt accumulates output from chunks until it sees a trailing
// "#" prompt, advancing the device's pager with a space whenever it
// appears. It treats a closed channel (EOF/connection reset on the
// underlying session) as end-of-output rather than an error, since this
// device is known to reset connections abruptly even after successfully
// delivering output.
func readUntilPrompt(chunks <-chan []byte, stdin interface{ Write([]byte) (int, error) }, timeout time.Duration) (string, error) {
	var buf bytes.Buffer
	pagerScanned := 0
	deadline := time.Now().Add(timeout)

	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return stripANSI(buf.String()), fmt.Errorf("timed out waiting for device output; got so far: %q", stripANSI(buf.String()))
		}

		select {
		case chunk, ok := <-chunks:
			if !ok {
				return stripANSI(buf.String()), nil
			}
			buf.Write(chunk)
		case <-time.After(300 * time.Millisecond):
			// No new data yet -- fall through and re-check what we have so
			// far for a pager prompt or a completed command prompt.
		}

		// Escape sequences (e.g. the device's trailing cursor-save code
		// after its prompt) can land between real output and the marker
		// we're looking for, so match against stripped content throughout.
		content := stripANSI(buf.String())

		if idx := indexAfter(content, pagerScanned, pagerMarker, pagerMarker2); idx >= 0 {
			pagerScanned = idx
			if _, err := stdin.Write([]byte(" ")); err != nil {
				return content, fmt.Errorf("advance pager: %w", err)
			}
			continue
		}

		trimmed := strings.TrimRight(content, " \t\r\n")
		if strings.HasSuffix(trimmed, "#") {
			return content, nil
		}
	}
}

// indexAfter returns the position just past the first occurrence of either
// marker found at or after `from` in s, or -1 if neither occurs there.
func indexAfter(s string, from int, markers ...string) int {
	if from > len(s) {
		from = len(s)
	}
	best := -1
	for _, m := range markers {
		if idx := strings.Index(s[from:], m); idx >= 0 {
			pos := from + idx + len(m)
			if best == -1 || pos < best {
				best = pos
			}
		}
	}
	return best
}
