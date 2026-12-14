package popup_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/RyanSaxe/rex-workspace/popup"
	tea "github.com/charmbracelet/bubbletea"
)

type testDetail struct{ body string }

func combinedFixture(ran *[]string) popup.Popup {
	left := popup.Popup{
		Noun: "alpha", OneLine: true, Start: 1,
		Tabs: []popup.Tab{{Name: "A0"}, {Name: "A1"}},
		Load: func(tab int, show func([]popup.Row)) ([]popup.Row, error) {
			if show != nil {
				show([]popup.Row{{ID: fmt.Sprintf("a%d", tab), Title: "partial", Data: "raw-a"}})
			}
			return []popup.Row{{ID: fmt.Sprintf("a%d", tab), Title: "Alpha Row", Data: "raw-a"}}, nil
		},
		Fetch: func(r popup.Row) (any, error) { return "left:" + r.Data.(string), nil },
		Actions: []popup.Action{{
			Key: "enter", Help: "open-a",
			When: func(tab int, r popup.Row) bool { return tab == 1 && r.Data == "raw-a" },
			RunTab: func(tab int, r popup.Row) tea.Cmd {
				*ran = append(*ran, fmt.Sprintf("left:%d:%s:%v", tab, r.ID, r.Data))
				return nil
			},
		}},
	}
	right := popup.Popup{
		Noun: "beta",
		Tabs: []popup.Tab{{Name: "B0"}},
		Load: func(tab int, _ func([]popup.Row)) ([]popup.Row, error) {
			return []popup.Row{{ID: fmt.Sprintf("b%d", tab), Title: "Beta Row", Data: "raw-b"}}, nil
		},
		Fetch: func(r popup.Row) (any, error) { return testDetail{body: "right:" + r.Data.(string)}, nil },
		Head:  func(r popup.Row, _ any, _ int) []string { return []string{"head:" + r.Data.(string)} },
		Body:  func(r popup.Row, d any, _ int) string { return d.(testDetail).body + ":" + r.ID },
		Actions: []popup.Action{
			{
				Key: "ctrl+t", Help: "add-b", Always: true,
				Run: func(r popup.Row) tea.Cmd {
					*ran = append(*ran, fmt.Sprintf("right-add:%v", r.Data))
					return nil
				},
			},
			{
				Key: "enter", Help: "open-b",
				Run: func(r popup.Row) tea.Cmd {
					*ran = append(*ran, fmt.Sprintf("right:%s:%v", r.ID, r.Data))
					return nil
				},
			},
		},
	}
	return popup.Combine(popup.Popup{}, left, right)
}

func mustLoadOne(t *testing.T, p popup.Popup, tab int, show func([]popup.Row)) popup.Row {
	t.Helper()
	rows, err := p.Load(tab, show)
	if err != nil || len(rows) != 1 {
		t.Fatalf("Load(%d) = %+v (%v), want 1 row", tab, rows, err)
	}
	return rows[0]
}

func mustFetch(t *testing.T, p popup.Popup, r popup.Row) any {
	t.Helper()
	d, err := p.Fetch(r)
	if err != nil {
		t.Fatalf("Fetch(%s) err = %v", r.ID, err)
	}
	return d
}

func TestCombineRoutesLoadsAndPreviews(t *testing.T) {
	var ran []string
	combined := combinedFixture(&ran)
	gotMeta := fmt.Sprintf("tabs:%d start:%d noun:%s oneLine:%v", len(combined.Tabs), combined.Start, combined.Noun, combined.OneLine)
	if gotMeta != "tabs:3 start:1 noun:alpha oneLine:false" {
		t.Fatalf("combined metadata = %s", gotMeta)
	}
	var shown []popup.Row
	rowA1 := mustLoadOne(t, combined, 1, func(r []popup.Row) { shown = r })
	if rowA1.ID != "a1" || len(shown) != 1 {
		t.Fatalf("Load(1) row=%+v shown=%+v", rowA1, shown)
	}
	if prev := mustFetch(t, combined, rowA1); prev != "left:raw-a" {
		t.Fatalf("Fetch(a1) = %#v", prev)
	}
	rowB0 := mustLoadOne(t, combined, 2, nil)
	detB := mustFetch(t, combined, rowB0)
	if head := strings.Join(combined.Head(rowB0, detB, 40), ","); head != "head:raw-b" {
		t.Fatalf("Head(b0) = %q", head)
	}
	if body := combined.Body(rowB0, detB, 40); body != "right:raw-b:b0" {
		t.Fatalf("Body(b0) = %q", body)
	}
}

func TestCombineScopesActionsInBubbleTea(t *testing.T) {
	var ran []string
	combined := combinedFixture(&ran)
	m := popup.New(combined, nil)
	m = popup.Drain(m, m.Init())
	m = popup.Drain(m, func() tea.Msg { return tea.WindowSizeMsg{Width: 90, Height: 24} })
	// Starts on tab 1 (A1); pressing Enter runs left's RunTab with local tab 1.
	m, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = popup.Drain(m, cmd)
	// Switch to tab 2 (B0); Enter runs right's Run, Ctrl+T runs right's Always action.
	m, cmd = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = popup.Drain(m, cmd)
	m, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = popup.Drain(m, cmd)
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	_ = popup.Drain(m, cmd)

	want := "left:1:a1:raw-a,right:b0:raw-b,right-add:raw-b"
	if got := strings.Join(ran, ","); got != want {
		t.Fatalf("combined actions ran %q, want %q", got, want)
	}
}

func TestCombineNestedAndNoFetchStaysNil(t *testing.T) {
	makePart := func(name, id string, val int) popup.Popup {
		return popup.Popup{
			OneLine: true,
			Tabs:    []popup.Tab{{Name: name}},
			Load:    func(int, func([]popup.Row)) ([]popup.Row, error) { return []popup.Row{{ID: id, Data: val}}, nil },
		}
	}
	a, b, c := makePart("A", "1", 1), makePart("B", "2", 2), makePart("C", "3", 3)
	nested := popup.Combine(popup.Combine(a, b), c)
	if nested.Fetch != nil || nested.Head != nil || nested.Body != nil || !nested.OneLine || len(nested.Tabs) != 3 {
		t.Fatalf("nested combine unexpected metadata: fetch=%v oneLine=%v tabs=%d", nested.Fetch != nil, nested.OneLine, len(nested.Tabs))
	}
	if empty := popup.Combine(); len(empty.Tabs) != 0 {
		t.Fatalf("Combine() had %d tabs", len(empty.Tabs))
	}
	if single := popup.Combine(a); len(single.Tabs) != 1 || single.Tabs[0].Name != "A" {
		t.Fatalf("Combine(a) = %+v", single)
	}
}
