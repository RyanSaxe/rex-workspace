// Multi-host Rex helpers: host discovery, concurrent snapshots, remote command
// execution, file transfer, and agent messaging with optional idle waiting.
package rex

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

//go:embed exec.lua
var execScript string

// WhoamiInfo is the identity and server metadata returned by `rex whoami --json`.
type WhoamiInfo struct {
	Account    string `json:"account"`
	Endpoint   string `json:"endpoint"`
	HostID     string `json:"host_id"`
	RexVersion string `json:"rex_version"`
	SessionID  string `json:"session_id"`
	WindowID   string `json:"window_id"`
	BlockID    string `json:"block_id"`
	Tailscale  struct {
		State   string `json:"state"`
		DNSName string `json:"dns_name"`
	} `json:"tailscale"`
}

// HostInfo is one remote Rex server returned by `rex hosts --json`.
type HostInfo struct {
	Label       string `json:"label"`
	Endpoint    string `json:"endpoint"`
	ThisMachine bool   `json:"this_machine"`
	Reached     bool   `json:"reached"`
}

// Whoami returns the identity of the local server (or host when non-empty).
func Whoami(host string) (WhoamiInfo, error) {
	var info WhoamiInfo
	err := (Rex{Host: host}).rexJSON(&info, "whoami", "--json")
	return info, err
}

// Hosts returns the remote hosts configured in Rex's home, excluding empty labels.
func Hosts() ([]HostInfo, error) {
	var out struct {
		Home  HostInfo   `json:"home"`
		Hosts []HostInfo `json:"hosts"`
	}
	if err := (Rex{}).rexJSON(&out, "hosts", "--json"); err != nil {
		return nil, err
	}
	return out.Hosts, nil
}

// SnapshotAll snapshots local (represented by "") and every host in hosts
// concurrently, tagging every Session and Pane with its host label. Hosts that
// cannot be reached are skipped only when at least one host succeeds, and
// reported together otherwise.
func SnapshotAll(hosts []string) ([]Snapshot, error) {
	targets := []string{""}
	for _, h := range hosts {
		if h != "" && !slices.Contains(targets, h) {
			targets = append(targets, h)
		}
	}
	snaps := make([]Snapshot, len(targets))
	errs := make([]error, len(targets))
	var wg sync.WaitGroup
	for i, h := range targets {
		wg.Go(func() {
			snaps[i], errs[i] = (Rex{Host: h}).Snapshot()
		})
	}
	wg.Wait()
	var ok []Snapshot
	var firstErr error
	for i := range snaps {
		if errs[i] == nil {
			ok = append(ok, snaps[i])
		} else if firstErr == nil {
			firstErr = fmt.Errorf("host %q: %w", targets[i], errs[i])
		}
	}
	if len(ok) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return ok, nil
}

// Exec runs command on the Rex server (local when r.Host == "", remote via -S
// otherwise) using rex.exec.run in Lua and returns stdout.
func (r Rex) Exec(cwd string, command []string) (string, error) {
	cmdJSON, err := json.Marshal(command)
	if err != nil {
		return "", err
	}
	args := r.serverArgs("do", "-", "command_json="+string(cmdJSON), "cwd="+cwd)
	cmd := exec.Command("rex", args...) //nolint:gosec // invokes local rex binary targeting configured server
	cmd.Stdin = strings.NewReader(execScript)
	raw, err := output(cmd)
	if err != nil {
		return "", err
	}
	var res struct {
		ExitCode int    `json:"exit_code"`
		Stdout   string `json:"stdout"`
		Stderr   string `json:"stderr"`
	}
	if err := json.Unmarshal([]byte(raw), &res); err != nil {
		return "", fmt.Errorf("decoding rex exec output: %w", err)
	}
	if res.ExitCode != 0 {
		msg := strings.TrimSpace(res.Stderr)
		if msg == "" {
			msg = fmt.Sprintf("exit status %d", res.ExitCode)
		}
		return res.Stdout, fmt.Errorf("remote command %v: %s", command, msg)
	}
	return strings.TrimSpace(res.Stdout), nil
}

// CopyFiles transfers relPaths from localRoot to remoteRoot on r.Host.
// When r.Host is empty, files are copied locally; on a remote Rex server they
// are streamed as a gzipped tar archive decoded via Rex's remote exec API so
// transfer works across all Rex versions without requiring SSH/rsync.
func (r Rex) CopyFiles(localRoot, remoteRoot string, relPaths []string) error {
	if len(relPaths) == 0 {
		return nil
	}
	archive, err := packTarGz(localRoot, relPaths)
	if err != nil {
		return err
	}
	b64 := base64.StdEncoding.EncodeToString(archive)
	script := `mkdir -p "$1" && printf '%s' "$2" | base64 -d | tar -xzf - -C "$1"`
	_, err = r.Exec("", []string{"/bin/sh", "-c", script, "sh", remoteRoot, b64})
	return err
}

func packTarGz(root string, relPaths []string) ([]byte, error) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, rel := range relPaths {
		if err := addFileToTar(tw, root, rel); err != nil {
			_ = tw.Close()
			_ = gz.Close()
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		_ = gz.Close()
		return nil, err
	}
	return buf.Bytes(), gz.Close()
}

func addFileToTar(tw *tar.Writer, root, rel string) error {
	full := filepath.Join(root, rel)
	info, err := os.Lstat(full)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if info.IsDir() {
		return nil
	}
	link := ""
	if info.Mode()&os.ModeSymlink != 0 {
		if link, err = os.Readlink(full); err != nil {
			return err
		}
	}
	hdr, err := tar.FileInfoHeader(info, link)
	if err != nil {
		return err
	}
	hdr.Name = filepath.ToSlash(rel)
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	if link != "" {
		return nil
	}
	f, err := os.Open(full) //nolint:gosec // opens git-listed file inside local repository
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_, err = io.Copy(tw, f)
	return err
}

// Send delivers text and Enter to pane p. When waitIdle is true, Send waits up
// to timeout for p's agent status to become idle, done, blocked, or error
// before submitting.
func (r Rex) Send(p Pane, text string, waitIdle bool, timeout time.Duration) error {
	if waitIdle {
		if err := r.waitForIdle(p, timeout); err != nil {
			return err
		}
	}
	if _, err := r.rex("send", "-s", p.Session, "-b", p.ID, "--", text); err != nil {
		return err
	}
	_, err := r.rex("send-key", "-s", p.Session, "-b", p.ID, "enter")
	return err
}

func isReadyStatus(s Status) bool {
	return s == Idle || s == Done || s == Blocked || s == Error || s == Open
}

func (r Rex) waitForIdle(p Pane, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	if s, err := r.Snapshot(); err == nil {
		for _, cur := range s.Panes {
			if cur.ID == p.ID && isReadyStatus(cur.Status) {
				return nil
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	args := r.serverArgs("events", "--all", "--json")
	cmd := exec.CommandContext(ctx, "rex", args...) //nolint:gosec // streams events from configured Rex server
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	defer func() { _ = cmd.Wait() }()
	return scanUntilIdle(ctx, out, p.ID)
}

func scanUntilIdle(ctx context.Context, out io.Reader, blockID string) error {
	lines := bufio.NewScanner(out)
	lines.Buffer(make([]byte, 1<<20), 1<<20)
	for lines.Scan() {
		if eventShowsIdle(lines.Bytes(), blockID) {
			return nil
		}
	}
	if ctx.Err() != nil {
		return fmt.Errorf("timed out waiting for block %s to become idle", blockID)
	}
	return errors.New("rex event stream closed before target became idle")
}

func eventShowsIdle(raw []byte, blockID string) bool {
	var e struct {
		Payload struct {
			Event struct {
				Type    string
				Payload struct {
					BlockID string `json:"block_id"`
					Name    string `json:"name"`
					Status  string `json:"status"`
					Data    struct {
						Status string `json:"status"`
					} `json:"data"`
				}
			}
		}
	}
	if json.Unmarshal(raw, &e) != nil {
		return false
	}
	ev := e.Payload.Event
	if ev.Type != "block_event" || !strings.HasPrefix(ev.Payload.Name, "program_status") {
		return false
	}
	if ev.Payload.BlockID != "" && ev.Payload.BlockID != blockID {
		return false
	}
	statusStr := ev.Payload.Status
	if statusStr == "" {
		statusStr = ev.Payload.Data.Status
	}
	s, ok := ParseStatus(statusStr)
	return ok && isReadyStatus(s)
}
