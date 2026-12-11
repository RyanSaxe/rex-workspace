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
	script := `#!/bin/sh
echo "$*" >> ` + calls + `
if [ "$1" = "--autostart=false" ]; then shift; fi
if [ "$1" = "-S" ]; then shift 2; fi
case "$1" in
whoami)
  printf '{"host_id":"mac-1","account":"ryan","endpoint":"local","rex_version":"0.1.0"}\n'
  ;;
hosts)
  printf '{"home":{"label":"mac","this_machine":true,"reached":true},"hosts":[{"label":"gpu","endpoint":"https://gpu.ts.net","reached":true}]}\n'
  ;;
do)
  cat >/dev/null
  printf '{"ok":true,"stdout":"hello-remote\\n","stderr":"","exit_code":0}\n'
  ;;
esac`
	installFakeRex(t, script)

	w, err := rex.Whoami("")
	if err != nil || w.HostID != "mac-1" {
		t.Fatalf("Whoami() = %+v (%v)", w, err)
	}
	hosts, err := rex.Hosts()
	if err != nil || len(hosts) != 1 {
		t.Fatalf("Hosts() = %+v (%v)", hosts, err)
	}
	out, err := rex.Rex{Host: "gpu"}.Exec("/tmp", []string{"echo", "hello"})
	if err != nil || out != "hello-remote" {
		t.Fatalf("Exec() = %q (%v)", out, err)
	}
	rawCalls, _ := os.ReadFile(calls) //nolint:gosec // reads temp calls log
	if !strings.Contains(string(rawCalls), "--autostart=false -S gpu do -") {
		t.Errorf("calls did not pass -S gpu:\n%s", rawCalls)
	}
}

func TestSendWithWaitIdle(t *testing.T) {
	calls := filepath.Join(t.TempDir(), "calls")
	script := `#!/bin/sh
echo "$*" >> ` + calls + `
if [ "$1" = "--autostart=false" ]; then shift; fi
if [ "$1" = "-S" ]; then shift 2; fi
case "$1" in
do)
  cat >/dev/null
  printf '{"sessions":[{"id":"s1","label":"repo"}],"panes":[{"session":"s1","label":"repo","id":"b1","status":"working","shown":{}}]}\n'
  ;;
send|send-key)
  exit 0
  ;;
events)
  printf '{"payload":{"event":{"type":"block_event","payload":{"block_id":"b1","name":"program_status","status":"working"}}}}\n'
  printf '{"payload":{"event":{"type":"block_event","payload":{"block_id":"b1","name":"program_status","status":"idle"}}}}\n'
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
	for _, want := range []string{"-S gpu send -s s1 -b b1 -- run tests", "-S gpu send-key -s s1 -b b1 enter", "-S gpu events --all --json"} {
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
