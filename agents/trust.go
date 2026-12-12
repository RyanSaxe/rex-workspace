// Workspace folder trust updates for Claude Code, Codex, and Antigravity configs.
package agents

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/BurntSushi/toml"
)

// TrustFolder records root, a folder's real path, as trusted in Claude Code's,
// Codex's and Antigravity's configs under home so an agent starts there
// without prompting. Any CLI without an existing config file is left alone.
func TrustFolder(home, root string) error {
	claude := filepath.Join(cmp.Or(os.Getenv("CLAUDE_CONFIG_DIR"), home), ".claude.json")
	if err := trustInClaude(home, claude, root); err != nil {
		return err
	}
	codex := filepath.Join(cmp.Or(os.Getenv("CODEX_HOME"), filepath.Join(home, ".codex")), "config.toml")
	if err := trustInCodex(home, codex, root); err != nil {
		return err
	}
	return trustInAntigravity(home, AntigravitySettingsPath(home), root)
}

func trustInClaude(home, file, root string) error {
	if _, err := os.Stat(file); errors.Is(err, fs.ErrNotExist) { //nolint:gosec // checks local Claude config from CLAUDE_CONFIG_DIR or ~
		return nil
	}
	unlock, err := lockBeside(home, file)
	if err != nil {
		return err
	}
	defer unlock()
	data, err := os.ReadFile(file) //nolint:gosec // reads local Claude config from CLAUDE_CONFIG_DIR or ~
	if err != nil {
		return err
	}
	config, err := decodeObject(data)
	if err != nil {
		return fmt.Errorf("reading %s: %w", tilde(home, file), err)
	}
	projects, err := decodeObject(config["projects"])
	if err != nil {
		return fmt.Errorf("reading %s's projects: %w", tilde(home, file), err)
	}
	project, err := decodeObject(projects[root])
	if err != nil {
		return fmt.Errorf("reading %s's entry for %s: %w", tilde(home, file), root, err)
	}
	project["hasTrustDialogAccepted"] = json.RawMessage("true")
	if projects[root], err = encodeJSON(project, ""); err != nil {
		return err
	}
	if config["projects"], err = encodeJSON(projects, ""); err != nil {
		return err
	}
	out, err := encodeJSON(config, "  ")
	if err != nil {
		return err
	}
	return replaceFile(file, append(out, '\n'))
}

func decodeObject(data json.RawMessage) (map[string]json.RawMessage, error) {
	var o map[string]json.RawMessage
	if len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, &o); err != nil {
			return nil, err
		}
	}
	if o == nil {
		o = map[string]json.RawMessage{}
	}
	return o, nil
}

func encodeJSON(v any, indent string) (json.RawMessage, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", indent)
	err := encoder.Encode(v)
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), err
}

func trustInCodex(home, file, root string) error {
	data, err := os.ReadFile(file) //nolint:gosec // reads local Codex config from CODEX_HOME or ~/.codex
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	var config map[string]any
	if _, err := toml.Decode(string(data), &config); err != nil {
		return fmt.Errorf("reading %s: %w", tilde(home, file), err)
	}
	projects, ok := config["projects"].(map[string]any)
	if !ok {
		projects = map[string]any{}
		config["projects"] = projects
	}
	project, ok := projects[root].(map[string]any)
	if !ok {
		project = map[string]any{}
		projects[root] = project
	}
	project["trust_level"] = "trusted"
	var out bytes.Buffer
	if err := toml.NewEncoder(&out).Encode(config); err != nil {
		return err
	}
	return replaceFile(file, out.Bytes())
}

func trustInAntigravity(home, file, root string) error {
	data, err := os.ReadFile(file) //nolint:gosec // reads local Antigravity settings from ANTIGRAVITY_APP_DATA_DIR or ~/.gemini
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	config, err := decodeObject(data)
	if err != nil {
		return fmt.Errorf("reading %s: %w", tilde(home, file), err)
	}
	var trusted []string
	if raw := config["trustedWorkspaces"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &trusted); err != nil {
			return fmt.Errorf("reading %s's trustedWorkspaces: %w", tilde(home, file), err)
		}
	}
	if slices.Contains(trusted, root) {
		return nil
	}
	if config["trustedWorkspaces"], err = encodeJSON(append(trusted, root), ""); err != nil {
		return err
	}
	out, err := encodeJSON(config, "  ")
	if err != nil {
		return err
	}
	return replaceFile(file, append(out, '\n'))
}

func lockBeside(home, file string) (unlock func(), err error) {
	lock := file + ".lock"
	for waited := time.Duration(0); ; waited += 50 * time.Millisecond {
		err := os.Mkdir(lock, 0o750) //nolint:gosec // creates proper-lockfile directory beside local agent config
		if err == nil {
			return func() { _ = os.Remove(lock) }, nil //nolint:gosec // releases lock directory created above
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		if info, err := os.Stat(lock); err == nil && time.Since(info.ModTime()) > 10*time.Second { //nolint:gosec // checks stale lock directory beside local agent config
			if err := os.Remove(lock); err != nil && !errors.Is(err, fs.ErrNotExist) { //nolint:gosec // removes stale lock directory beside local agent config
				return nil, fmt.Errorf("taking over %s, which was left for %s: %w", tilde(home, lock), time.Since(info.ModTime()).Round(time.Second), err)
			}
			continue
		}
		if waited >= 5*time.Second {
			return nil, fmt.Errorf("%s stayed locked for 5 s, so try again", tilde(home, lock))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func replaceFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // ensures parent dir for local agent config file
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name) //nolint:gosec // cleans up temp file created in dir above
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name) //nolint:gosec // cleans up temp file created in dir above
		return err
	}
	if err := os.Rename(name, path); err != nil { //nolint:gosec // atomically replaces local agent config file
		_ = os.Remove(name) //nolint:gosec // cleans up temp file created in dir above
		return err
	}
	return nil
}
