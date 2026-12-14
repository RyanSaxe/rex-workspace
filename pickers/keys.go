// Rex keybindings popup listing active keymap entries and action descriptions.
package pickers

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/RyanSaxe/rex-workspace/popup"
	"github.com/RyanSaxe/rex-workspace/rex"
)

// Keys returns a popup listing the active Rex key bindings from r.Keymap().
func Keys(b rex.Backend) popup.Popup {
	return popup.Popup{
		Noun: "keys", OneLine: true,
		Tabs: []popup.Tab{{Name: "Keys", Empty: "No Rex key bindings."}},
		Load: func(_ int, _ func([]popup.Row)) ([]popup.Row, error) {
			r, ok := b.(rex.Rex)
			if !ok {
				return nil, nil
			}
			bindings, titles, err := r.Keymap()
			if err != nil {
				return nil, err
			}
			return keyRows(bindings, titles), nil
		},
	}
}

func keyRows(bindings []rex.Binding, titles map[string]string) []popup.Row {
	type entry struct{ keys, does, from string }
	entries := make([]entry, 0, len(bindings))
	width := 0
	for _, b := range bindings {
		does := cmp.Or(titles[b.Action], b.Action)
		if b.Action == "client.key.forward" {
			does = "Lua function"
		}
		for _, k := range slices.Sorted(maps.Keys(b.Args)) {
			does += fmt.Sprintf(" %s=%v", k, b.Args[k])
		}
		ks := strings.Join(b.Keys, " ")
		width = max(width, utf8.RuneCountInString(ks))
		entries = append(entries, entry{ks, does, b.Source})
	}
	rows := make([]popup.Row, len(entries))
	for i, k := range entries {
		rows[i] = popup.Row{ID: strconv.Itoa(i), Title: fmt.Sprintf("%-*s  %s", width, k.keys, k.does), Detail: k.from, Tag: popup.Dim.SetString(k.from)}
	}
	return rows
}
