// Multi-host Rex helpers: host discovery, concurrent snapshots, remote command
// execution, file transfer, and agent messaging with optional idle waiting.
package rex

import (
	"archive/tar"
	"bufio"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const remoteExecWrapper = `marker="$1"; cwd="$2"; shift 2
out=$(mktemp) || exit 1
err=$(mktemp) || { rm -f "$out"; exit 1; }
if [ -n "$cwd" ] && ! cd "$cwd" 2>"$err"; then
  rc=1
else
  "$@" >"$out" 2>"$err"
  rc=$?
fi
printf '\n__RWS_OUT_%s__\n' "$marker"
base64 < "$out" | tr -d '\r\n'
printf '\n__RWS_ERR_%s__\n' "$marker"
base64 < "$err" | tr -d '\r\n'
printf '\n__RWS_RC_%s__%d__RWS_END_%s__\n' "$marker" "$rc" "$marker"
rm -f "$out" "$err"
exit "$rc"`

const remoteCopyWrapper = `stty -echo 2>/dev/null || true
umask 077
d="$1"; end="$2"
mkdir -p "$d" || exit 1
tmp=$(mktemp) || exit 1
while IFS= read -r line; do
  line=${line%$(printf '\r')}
  [ "$line" = "$end" ] && break
  printf '%s' "$line" >> "$tmp"
done
base64 -d < "$tmp" | tar -xzf - -C "$d"
rc=$?
rm -f "$tmp"
exit "$rc"`

const b64LineWidth = 76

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

type rawHostEntry struct {
	Label       string `json:"label"`
	Endpoint    string `json:"endpoint"`
	ThisMachine bool   `json:"this_machine"`
	Reached     bool   `json:"reached"`
	Host        *struct {
		Label     string   `json:"label"`
		Endpoints []string `json:"endpoints"`
	} `json:"host"`
}

func (e rawHostEntry) toHostInfo() HostInfo {
	if e.Host != nil && e.Host.Label != "" {
		ep := ""
		if len(e.Host.Endpoints) > 0 {
			ep = e.Host.Endpoints[0]
		}
		return HostInfo{Label: e.Host.Label, Endpoint: ep}
	}
	return HostInfo{Label: e.Label, Endpoint: e.Endpoint, ThisMachine: e.ThisMachine, Reached: e.Reached}
}

// Whoami returns the identity of the local server (or host when non-empty).
func Whoami(host string) (WhoamiInfo, error) {
	var info WhoamiInfo
	err := (Rex{Host: host}).rexJSON(&info, "whoami", "--json")
	return info, err
}

// Hosts returns the remote hosts configured in Rex's home, excluding empty labels.
func Hosts() ([]HostInfo, error) {
	cmd := exec.Command("rex", "--autostart=false", "hosts", "--json") //nolint:gosec // invokes local rex binary with fixed args
	cmd.Env = cleanRexEnv()
	raw, err := output(cmd)
	if err != nil {
		return nil, err
	}
	return parseHostsJSON([]byte(raw))
}

func parseHostsJSON(data []byte) ([]HostInfo, error) {
	var out struct {
		Hosts []rawHostEntry `json:"hosts"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	hosts := make([]HostInfo, 0, len(out.Hosts))
	for _, entry := range out.Hosts {
		info := entry.toHostInfo()
		if info.Label != "" {
			hosts = append(hosts, info)
		}
	}
	return hosts, nil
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
			firstErr = fmt.Errorf("host %q: %w", cmp.Or(targets[i], "local"), errs[i])
		}
	}
	if len(ok) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return ok, nil
}

// Exec runs command locally when r.Host == "", or on the target remote Rex
// server via a transient remote terminal block when r.Host != "", returning
// trimmed stdout.
func (r Rex) Exec(cwd string, command []string) (string, error) {
	if len(command) == 0 {
		return "", errors.New("empty command")
	}
	if r.Host == "" {
		return execLocal(cwd, command)
	}
	return r.execRemote(cwd, command)
}

func execLocal(cwd string, command []string) (string, error) {
	cmd := exec.Command(command[0], command[1:]...) //nolint:gosec // executes caller-supplied command locally
	if cwd != "" {
		cmd.Dir = cwd
	}
	return output(cmd)
}

func (r Rex) execRemote(cwd string, command []string) (string, error) {
	marker := fmt.Sprintf("RWS_%d", time.Now().UnixNano())
	args := []string{
		"new", "_rws_exec_" + marker, "--keep-open", "--shell=none", "--json",
		"--", "/bin/sh", "-c", remoteExecWrapper, "sh", marker, cwd,
	}
	args = append(args, command...)
	var made struct {
		ID      string `json:"session_id"`
		Windows []struct {
			Blocks []string `json:"block_ids"`
		} `json:"initial_windows"`
	}
	if err := r.rexJSON(&made, args...); err != nil {
		return "", err
	}
	defer func() { _, _ = r.rex("kill", made.ID) }()
	if len(made.Windows) == 0 || len(made.Windows[0].Blocks) == 0 {
		return "", errors.New("remote exec session created with no terminal block")
	}
	blockID := made.Windows[0].Blocks[0]
	_, _ = r.rex("wait", "-s", made.ID, blockID, "--json")
	captured, err := r.rex("capture", "-s", made.ID, "-b", blockID, "--format", "text", "--unwrap", "--trim")
	if err != nil {
		return "", err
	}
	stdout, stderr, rc, err := parseExecCapture(captured, marker)
	if err != nil {
		return "", err
	}
	if rc != 0 {
		msg := strings.TrimSpace(stderr)
		if msg == "" {
			msg = fmt.Sprintf("exit status %d", rc)
		}
		return strings.TrimSpace(stdout), fmt.Errorf("remote command failed: %s", msg)
	}
	return strings.TrimSpace(stdout), nil
}

func parseExecCapture(captured, marker string) (stdout, stderr string, rc int, err error) {
	outTag := "__RWS_OUT_" + marker + "__"
	errTag := "__RWS_ERR_" + marker + "__"
	rcTag := "__RWS_RC_" + marker + "__"
	endTag := "__RWS_END_" + marker + "__"

	_, afterOut, ok := strings.Cut(captured, outTag)
	if !ok {
		return "", "", 1, fmt.Errorf("missing output marker in remote exec capture: %s", strings.TrimSpace(captured))
	}
	outB64, afterErr, ok := strings.Cut(afterOut, errTag)
	if !ok {
		return "", "", 1, errors.New("missing stderr marker in remote exec capture")
	}
	errB64, afterRC, ok := strings.Cut(afterErr, rcTag)
	if !ok {
		return "", "", 1, errors.New("missing exit-code marker in remote exec capture")
	}
	rcStr, _, ok := strings.Cut(afterRC, endTag)
	if !ok {
		return "", "", 1, errors.New("missing end marker in remote exec capture")
	}
	outBytes, err := decodeBase64Field(outB64)
	if err != nil {
		return "", "", 1, fmt.Errorf("decoding remote stdout: %w", err)
	}
	errBytes, err := decodeBase64Field(errB64)
	if err != nil {
		return "", "", 1, fmt.Errorf("decoding remote stderr: %w", err)
	}
	code, err := strconv.Atoi(strings.TrimSpace(rcStr))
	if err != nil {
		return "", "", 1, fmt.Errorf("parsing remote exit code %q: %w", rcStr, err)
	}
	return string(outBytes), string(errBytes), code, nil
}

func decodeBase64Field(raw string) ([]byte, error) {
	clean := strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, raw)
	if clean == "" {
		return nil, nil
	}
	return base64.StdEncoding.DecodeString(clean)
}

// CopyFiles transfers relPaths from localRoot to remoteRoot on r.Host.
// Files are streamed as a gzipped tar archive over Rex's stdin-backed send
// pipe into a transient remote session so secret contents (such as .env) never
// appear in local or remote process argv (/proc/<pid>/cmdline).
func (r Rex) CopyFiles(localRoot, remoteRoot string, relPaths []string) error {
	if len(relPaths) == 0 {
		return nil
	}
	archive, err := packTarGz(localRoot, relPaths)
	if err != nil {
		return err
	}
	if r.Host == "" {
		return extractTarGzLocal(remoteRoot, archive)
	}
	return r.streamTarGzRemote(remoteRoot, archive)
}

func extractTarGzLocal(dest string, archive []byte) error {
	if err := os.MkdirAll(dest, 0o750); err != nil {
		return err
	}
	cmd := exec.Command("tar", "-xzf", "-", "-C", dest) //nolint:gosec // extracts archive built locally into destination worktree
	cmd.Stdin = bytes.NewReader(archive)
	_, err := output(cmd)
	return err
}

func (r Rex) streamTarGzRemote(remoteRoot string, archive []byte) error {
	marker := fmt.Sprintf("RWS_COPY_%d", time.Now().UnixNano())
	endToken := "__RWS_COPY_END_" + marker + "__"
	var made struct {
		ID      string `json:"session_id"`
		Windows []struct {
			Blocks []string `json:"block_ids"`
		} `json:"initial_windows"`
	}
	args := []string{
		"new", "_rws_copy_" + marker, "--keep-open", "--shell=none", "--json",
		"--", "/bin/sh", "-c", remoteCopyWrapper, "sh", remoteRoot, endToken,
	}
	if err := r.rexJSON(&made, args...); err != nil {
		return err
	}
	defer func() { _, _ = r.rex("kill", made.ID) }()
	if len(made.Windows) == 0 || len(made.Windows[0].Blocks) == 0 {
		return errors.New("remote copy session created with no terminal block")
	}
	blockID := made.Windows[0].Blocks[0]
	payload := wrapBase64Lines(base64.StdEncoding.EncodeToString(archive), endToken)
	sendCmd := exec.Command("rex", r.serverArgs("send", "-s", made.ID, "-b", blockID)...) //nolint:gosec // streams base64 tar archive over rex send stdin
	sendCmd.Env = cleanRexEnv()
	sendCmd.Stdin = strings.NewReader(payload)
	if _, err := output(sendCmd); err != nil {
		return err
	}
	waitOut, waitErr := r.rex("wait", "-s", made.ID, blockID, "--json")
	if waitErr != nil {
		detail, _ := r.rex("capture", "-s", made.ID, "-b", blockID, "--format", "text", "--unwrap", "--trim")
		if msg := strings.TrimSpace(detail); msg != "" {
			return fmt.Errorf("remote file sync failed: %s", msg)
		}
		return fmt.Errorf("remote file sync failed (%s): %w", waitOut, waitErr)
	}
	return nil
}

func wrapBase64Lines(b64, endToken string) string {
	var b strings.Builder
	b.Grow(len(b64) + len(b64)/b64LineWidth + len(endToken) + 4)
	for off := 0; off < len(b64); off += b64LineWidth {
		end := min(off+b64LineWidth, len(b64))
		b.WriteString(b64[off:end])
		b.WriteByte('\n')
	}
	b.WriteString(endToken)
	b.WriteByte('\n')
	return b.String()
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
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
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
	if ready, err := r.paneIsReady(p); err == nil && ready {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	args := r.serverArgs("events", "-s", p.Session, "--json")
	cmd := exec.CommandContext(ctx, "rex", args...) //nolint:gosec // streams events from configured Rex server
	cmd.Env = cleanRexEnv()
	out, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return err
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return err
	}
	defer func() {
		cancel()
		_ = cmd.Wait()
	}()
	return scanUntilIdle(ctx, out, p.ID, func() bool {
		ready, qErr := r.paneIsReady(p)
		return qErr == nil && ready
	})
}

func (r Rex) paneIsReady(p Pane) (bool, error) {
	var res struct {
		Records []struct {
			ID    string `json:"id"`
			State string `json:"state"`
		} `json:"records"`
	}
	if err := r.rexJSON(&res, "block", "call", "-s", p.Session, "-b", p.ID, "program_status"); err != nil {
		return false, err
	}
	state := ""
	for _, rec := range res.Records {
		if rec.ID == "" {
			state = rec.State
		}
	}
	if state == "" {
		return true, nil
	}
	s, ok := ParseStatus(state)
	return ok && isReadyStatus(s), nil
}

func scanUntilIdle(ctx context.Context, out io.Reader, blockID string, probe func() bool) error {
	lines := bufio.NewScanner(out)
	lines.Buffer(make([]byte, 1<<20), 1<<20)
	for lines.Scan() {
		var e programStatusEvent
		if json.Unmarshal(lines.Bytes(), &e) != nil {
			continue
		}
		ev := e.Payload.Event
		if ev.Type == "block_closed" && ev.Payload.BlockID == blockID {
			return fmt.Errorf("target block %s closed while waiting for idle", blockID)
		}
		if !isMatchingProgramStatus(ev, blockID) {
			continue
		}
		if eventPayloadIsIdle(ev.Payload) || (probe != nil && probe()) {
			return nil
		}
	}
	if ctx.Err() != nil {
		return fmt.Errorf("timed out waiting for block %s to become idle", blockID)
	}
	return errors.New("rex event stream closed before target became idle")
}

type programStatusEvent struct {
	Payload struct {
		Event rexBlockEvent `json:"event"`
	} `json:"payload"`
}

type rexBlockEvent struct {
	Type    string            `json:"type"`
	Payload rexBlockEventBody `json:"payload"`
}

type rexBlockEventBody struct {
	BlockID string `json:"block_id"`
	Name    string `json:"name"`
	State   string `json:"state"`
	Status  string `json:"status"`
	Payload struct {
		State  string `json:"state"`
		Status string `json:"status"`
		Record struct {
			ID    string `json:"id"`
			State string `json:"state"`
		} `json:"record"`
	} `json:"payload"`
	Data struct {
		State  string `json:"state"`
		Status string `json:"status"`
	} `json:"data"`
}

func isMatchingProgramStatus(ev rexBlockEvent, blockID string) bool {
	if ev.Type != "block_event" || !strings.HasPrefix(ev.Payload.Name, "program_status") {
		return false
	}
	return ev.Payload.BlockID == "" || ev.Payload.BlockID == blockID
}

func eventPayloadIsIdle(p rexBlockEventBody) bool {
	if p.Payload.Record.ID != "" {
		return false
	}
	statusStr := cmp.Or(p.Payload.Record.State, p.Payload.State, p.Payload.Status, p.State, p.Status, p.Data.State, p.Data.Status)
	s, ok := ParseStatus(statusStr)
	return ok && isReadyStatus(s)
}
