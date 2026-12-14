// Rex keybindings popup listing active keymap entries and optional
// default-keys.tsv shortcuts from the user's Rex config directory.
package pickers

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/RyanSaxe/rex-workspace/popup"
	"github.com/RyanSaxe/rex-workspace/rex"
)

type keyEntry struct{ keys, does, from string }

// Keys returns a popup listing active Rex key bindings from r.Keymap() plus
// optional default shortcuts from $XDG_CONFIG_HOME/rex/default-keys.tsv.
func Keys(b rex.Backend) popup.Popup {
	return popup.Popup{
		Noun: "keys", OneLine: true,
		Tabs: []popup.Tab{{Name: "Keys", Empty: "No Rex key bindings."}},
		Load: func(_ int, _ func([]popup.Row)) ([]popup.Row, error) {
			return loadKeyRows(b)
		},
	}
}

func loadKeyRows(b rex.Backend) ([]popup.Row, error) {
	var entries []keyEntry
	if r, ok := b.(rex.Rex); ok {
		bindings, titles, err := r.Keymap()
		if err != nil {
			return nil, err
		}
		entries = append(entries, bindingEntries(bindings, titles)...)
	}
	defaults, err := defaultKeyEntries()
	if err != nil {
		return nil, err
	}
	entries = append(entries, defaults...)
	return formatKeyRows(entries), nil
}

func bindingEntries(bindings []rex.Binding, titles map[string]string) []keyEntry {
	entries := make([]keyEntry, 0, len(bindings))
	for _, b := range bindings {
		does := cmp.Or(titles[b.Action], b.Action)
		if b.Action == "client.key.forward" {
			does = "Lua function"
		}
		for _, k := range slices.Sorted(maps.Keys(b.Args)) {
			does += fmt.Sprintf(" %s=%v", k, b.Args[k])
		}
		entries = append(entries, keyEntry{strings.Join(b.Keys, " "), does, b.Source})
	}
	return entries
}

func defaultKeyEntries() ([]keyEntry, error) {
	home, _ := os.UserHomeDir()
	cfgBase := cmp.Or(os.Getenv("XDG_CONFIG_HOME"), filepath.Join(home, ".config"))
	path := filepath.Join(cfgBase, "rex", "default-keys.tsv")
	data, err := os.ReadFile(path) //nolint:gosec // reads optional Rex default-keys.tsv from user config dir
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []keyEntry
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		if f := strings.Split(line, "\t"); len(f) == 3 {
			out = append(out, keyEntry{f[0], f[1], "Rex"})
		}
	}
	return out, nil
}

func formatKeyRows(entries []keyEntry) []popup.Row {
	width := 0
	for _, k := range entries {
		width = max(width, utf8.RuneCountInString(k.keys))
	}
	rows := make([]popup.Row, len(entries))
	for i, k := range entries {
		rows[i] = popup.Row{
			ID:     strconv.Itoa(i),
			Title:  fmt.Sprintf("%-*s  %s", width, k.keys, k.does),
			Detail: k.from,
			Tag:    popup.Dim.SetString(k.from),
		}
	}
	return rows
}
