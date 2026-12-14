// Tabbed popup composition: merges independent Popups into one frame while
// keeping each part's tab indices, row payloads, previews, and actions isolated.
package popup

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
)

type combinedData struct {
	part int
	data any
}

type combinedPart struct {
	popup  Popup
	offset int
	count  int
}

// Combine merges multiple Popups into one tabbed Popup. Each part keeps its
// own tab indices (0..len(p.Tabs)-1), Load/Fetch/Head/Body handlers, and
// tab-scoped Actions. Empty popups (no tabs) are ignored.
func Combine(popups ...Popup) Popup {
	parts, tabs := collectCombinedParts(popups)
	switch len(parts) {
	case 0:
		return Popup{}
	case 1:
		return parts[0].popup
	}
	out := Popup{
		Noun:    combinedNoun(parts),
		OneLine: allOneLine(parts),
		Tabs:    tabs,
		Start:   initialCombinedStart(parts[0].popup),
		Load:    combinedLoad(parts),
		Fetch:   combinedFetch(parts),
		Head:    combinedHead(parts),
		Body:    combinedBody(parts),
		Actions: combinedActions(parts),
	}
	return out
}

func collectCombinedParts(popups []Popup) ([]combinedPart, []Tab) {
	var parts []combinedPart
	var tabs []Tab
	for _, p := range popups {
		if len(p.Tabs) == 0 {
			continue
		}
		parts = append(parts, combinedPart{popup: p, offset: len(tabs), count: len(p.Tabs)})
		tabs = append(tabs, p.Tabs...)
	}
	return parts, tabs
}

func combinedNoun(parts []combinedPart) string {
	for _, part := range parts {
		if part.popup.Noun != "" {
			return part.popup.Noun
		}
	}
	return ""
}

func allOneLine(parts []combinedPart) bool {
	for _, part := range parts {
		if !part.popup.OneLine {
			return false
		}
	}
	return true
}

func initialCombinedStart(first Popup) int {
	if first.Start >= 0 && first.Start < len(first.Tabs) {
		return first.Start
	}
	return 0
}

func wrapRows(part int, rows []Row) []Row {
	if len(rows) == 0 {
		return rows
	}
	out := make([]Row, len(rows))
	for i, r := range rows {
		r.Data = combinedData{part: part, data: r.Data}
		out[i] = r
	}
	return out
}

func unwrapRow(r Row) (part int, raw Row, ok bool) {
	cd, isCombined := r.Data.(combinedData)
	if !isCombined {
		return -1, r, false
	}
	r.Data = cd.data
	return cd.part, r, true
}

func locateCombinedTab(parts []combinedPart, tab int) (partIdx, localTab int, ok bool) {
	for i, part := range parts {
		if tab >= part.offset && tab < part.offset+part.count {
			return i, tab - part.offset, true
		}
	}
	return -1, 0, false
}

func combinedLoad(parts []combinedPart) func(int, func([]Row)) ([]Row, error) {
	return func(tab int, show func([]Row)) ([]Row, error) {
		idx, localTab, ok := locateCombinedTab(parts, tab)
		if !ok || parts[idx].popup.Load == nil {
			return nil, nil
		}
		var wrappedShow func([]Row)
		if show != nil {
			wrappedShow = func(rows []Row) { show(wrapRows(idx, rows)) }
		}
		rows, err := parts[idx].popup.Load(localTab, wrappedShow)
		if err != nil {
			return nil, err
		}
		return wrapRows(idx, rows), nil
	}
}

func combinedFetch(parts []combinedPart) func(Row) (any, error) {
	hasFetch := false
	for _, part := range parts {
		if part.popup.Fetch != nil {
			hasFetch = true
			break
		}
	}
	if !hasFetch {
		return nil
	}
	return func(r Row) (any, error) {
		idx, raw, ok := unwrapRow(r)
		if !ok || idx < 0 || idx >= len(parts) || parts[idx].popup.Fetch == nil {
			return nil, nil
		}
		return parts[idx].popup.Fetch(raw)
	}
}

func combinedHead(parts []combinedPart) func(Row, any, int) []string {
	hasHead := false
	for _, part := range parts {
		if part.popup.Head != nil {
			hasHead = true
			break
		}
	}
	if !hasHead {
		return nil
	}
	return func(r Row, details any, w int) []string {
		idx, raw, ok := unwrapRow(r)
		if !ok || idx < 0 || idx >= len(parts) || parts[idx].popup.Head == nil {
			return nil
		}
		return parts[idx].popup.Head(raw, details, w)
	}
}

func combinedBody(parts []combinedPart) func(Row, any, int) string {
	hasBody := false
	for _, part := range parts {
		if part.popup.Body != nil {
			hasBody = true
			break
		}
	}
	if !hasBody {
		return nil
	}
	return func(r Row, details any, w int) string {
		idx, raw, ok := unwrapRow(r)
		if ok && idx >= 0 && idx < len(parts) && parts[idx].popup.Body != nil {
			return parts[idx].popup.Body(raw, details, w)
		}
		return fmt.Sprint(details)
	}
}

func combinedActions(parts []combinedPart) []Action {
	var actions []Action
	for _, part := range parts {
		for _, a := range part.popup.Actions {
			actions = append(actions, scopeAction(a, part.offset, part.count))
		}
	}
	return actions
}

func scopeAction(a Action, offset, count int) Action {
	origWhen := a.When
	origRun := a.Run
	origRunTab := a.RunTab
	a.When = func(tab int, r Row) bool {
		if tab < offset || tab >= offset+count {
			return false
		}
		if origWhen == nil {
			return true
		}
		_, raw, _ := unwrapRow(r)
		return origWhen(tab-offset, raw)
	}
	if origRun != nil {
		a.Run = func(r Row) tea.Cmd {
			_, raw, _ := unwrapRow(r)
			return origRun(raw)
		}
	}
	if origRunTab != nil {
		a.RunTab = func(tab int, r Row) tea.Cmd {
			_, raw, _ := unwrapRow(r)
			return origRunTab(tab-offset, raw)
		}
	}
	return a
}
