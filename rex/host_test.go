package rex_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/RyanSaxe/rex-workspace/rex"
)

func installFakeRex(t *testing.T, script string) string {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "rex"), []byte(script), 0o700); err != nil { //nolint:gosec // test writes fake rex shim to temp PATH
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	return bin
}

func TestWhoamiAndHostsAndHostRouting(t *testing.T) {
	calls := filepath.Join(t.TempDir(), "calls")
	captureOut := filepath.Join(t.TempDir(), "capture")
	script := `#!/bin/sh
echo "$*" >> ` + calls + `
if [ "$1" = "--autostart=false" ]; then shift; fi
if [ "$1" = "-S" ]; then shift 2; fi
case "$1" in
whoami)
  printf '{"host_id":"mac-1","account":"ryan","endpoint":"local","rex_version":"0.1.0"}\n'
  ;;
hosts)
  printf '{"home":{"label":"mac","this_machine":true,"reached":true},"hosts":[{"host":{"id":"host:1","label":"gpu","endpoints":["https://gpu.ts.net"]},"from":"home","held":false}]}\n'
  ;;
new)
  # Execute the remote wrapper locally in the fake shim and store its stdout for capture.
  while [ "$#" -gt 0 ] && [ "$1" != "--" ]; do shift; done
  shift
  "$@" > ` + captureOut + ` 2>&1 || true
  printf '{"session_id":"session:exec-1","initial_windows":[{"window_id":"window:1","block_ids":["block:exec-1"]}]}'
  ;;
wait)
  printf '{"exit_code":0}\n'
  ;;
capture)
  cat ` + captureOut + `
  ;;
kill)
  exit 0
  ;;
esac`
	installFakeRex(t, script)

	w, err := rex.Whoami("")
	if err != nil || w.HostID != "mac-1" {
		t.Fatalf("Whoami() = %+v (%v)", w, err)
	}
	hosts, err := rex.Hosts()
	if err != nil {
		t.Fatalf("Hosts() error: %v", err)
	}
	if want := []rex.HostInfo{{Label: "gpu", Endpoint: "https://gpu.ts.net"}}; !slices.Equal(hosts, want) {
		t.Fatalf("Hosts() = %+v, want %+v", hosts, want)
	}
	out, err := rex.Rex{Host: "gpu"}.Exec("/tmp", []string{"echo", "hello-remote"})
	if err != nil || out != "hello-remote" {
		t.Fatalf("Exec() = %q (%v)", out, err)
	}
	rawCalls, _ := os.ReadFile(calls) //nolint:gosec // reads temp calls log
	for _, want := range []string{"--autostart=false -S gpu new _rws_exec_", "-S gpu wait -s session:exec-1 block:exec-1", "-S gpu capture -s session:exec-1 -b block:exec-1", "-S gpu kill session:exec-1"} {
		if !strings.Contains(string(rawCalls), want) {
			t.Errorf("calls missing %q:\n%s", want, rawCalls)
		}
	}
}

func TestSendWithWaitIdle(t *testing.T) {
	calls := filepath.Join(t.TempDir(), "calls")
	script := `#!/bin/sh
echo "$*" >> ` + calls + `
if [ "$1" = "--autostart=false" ]; then shift; fi
if [ "$1" = "-S" ]; then shift 2; fi
case "$1" in
block)
  printf '{"records":[{"state":"working","app":"claude"}]}\n'
  ;;
send|send-key)
  exit 0
  ;;
events)
  printf '{"type":"session_event","payload":{"session_id":"s1","event":{"type":"block_event","payload":{"block_id":"b1","name":"program_status_changed","payload":{"record":{"state":"working"}}}}}}\n'
  printf '{"type":"session_event","payload":{"session_id":"s1","event":{"type":"block_event","payload":{"block_id":"b1","name":"program_status_changed","payload":{"record":{"state":"idle"}}}}}}\n'
  ;;
esac`
	installFakeRex(t, script)

	r := rex.Rex{Host: "gpu"}
	pane := rex.Pane{Host: "gpu", Session: "s1", ID: "b1"}
	if err := r.Send(pane, "run tests", true, 2*time.Second); err != nil {
		t.Fatalf("Send failed: %v", err)
	}
	rawCalls, _ := os.ReadFile(calls) //nolint:gosec // reads temp calls log
	text := string(rawCalls)
	for _, want := range []string{"-S gpu send -s s1 -b b1 -- run tests", "-S gpu send-key -s s1 -b b1 enter", "-S gpu events -s s1 --json"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in rex calls:\n%s", want, text)
		}
	}
}

func TestSnapshotAllTagsHosts(t *testing.T) {
	script := `#!/bin/sh
host="local"
if [ "$1" = "--autostart=false" ]; then shift; fi
if [ "$1" = "-S" ]; then host="$2"; shift 2; fi
case "$1" in
do)
  cat >/dev/null
  printf '{"sessions":[{"id":"s:'"$host"'","label":"repo"}],"panes":[{"session":"s:'"$host"'","label":"repo","id":"b:'"$host"'","app":"claude","status":"idle","shown":{}}]}\n'
  ;;
esac`
	installFakeRex(t, script)

	snaps, err := rex.SnapshotAll([]string{"gpu"})
	if err != nil {
		t.Fatalf("SnapshotAll failed: %v", err)
	}
	var gotHosts []string
	for _, s := range snaps {
		gotHosts = append(gotHosts, s.Host)
	}
	slices.Sort(gotHosts)
	if !slices.Equal(gotHosts, []string{"", "gpu"}) {
		t.Errorf("SnapshotAll hosts = %v, want [\"\" \"gpu\"]", gotHosts)
	}
}
