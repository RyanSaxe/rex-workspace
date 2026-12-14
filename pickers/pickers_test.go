package pickers_test

import (
	"strings"
	"testing"
	"time"

	"github.com/RyanSaxe/rex-workspace/pickers"
	"github.com/RyanSaxe/rex-workspace/popup"
	"github.com/RyanSaxe/rex-workspace/rex"
	tea "github.com/charmbracelet/bubbletea"
)

type fakeSenderBackend struct {
	rex.Backend
	snap    rex.Snapshot
	capture string
	sent    []string
	focused []string
}

func (f *fakeSenderBackend) Snapshot() (rex.Snapshot, error) { return f.snap, nil }

func (f *fakeSenderBackend) Capture(rex.Pane) (string, error) { return f.capture, nil }

func (f *fakeSenderBackend) Focus(p rex.Pane) error {
	f.focused = append(f.focused, p.ID)
	return nil
}

func (f *fakeSenderBackend) Send(p rex.Pane, text string, _ bool, _ time.Duration) error {
	f.sent = append(f.sent, p.ID+":"+text)
	return nil
}

func mustLoadRow(t *testing.T, p popup.Popup, tab int) popup.Row {
	t.Helper()
	rows, err := p.Load(tab, nil)
	if err != nil || len(rows) != 1 {
		t.Fatalf("Load(%d) = %+v (%v), want 1 row", tab, rows, err)
	}
	return rows[0]
}

func TestAgentsReplySendsMessageInline(t *testing.T) {
	b := &fakeSenderBackend{
		snap: rex.Snapshot{
			Sessions: []rex.Session{{ID: "s1", Label: "demo"}},
			Panes: []rex.Pane{{
				Session: "s1", Label: "demo", ID: "b1", Title: "reviewer",
				App: "claude", Status: rex.Blocked,
			}},
		},
		capture: "Proceed with refactor? [y/n]\n",
	}

	p := pickers.Agents(b, pickers.Options{Home: t.TempDir()})
	m := popup.New(p, nil)
	m = popup.Drain(m, m.Init())
	m = popup.Drain(m, func() tea.Msg { return tea.WindowSizeMsg{Width: 90, Height: 24} })

	// Press Ctrl+S to open the inline send prompt, type answer, and press Enter.
	m, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	m = popup.Drain(m, cmd)
	for _, r := range "yes, ship it" {
		m, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = popup.Drain(m, cmd)
	}
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	_ = popup.Drain(m, cmd)

	if len(b.sent) != 1 || b.sent[0] != "b1:yes, ship it" {
		t.Fatalf("sent = %v, want [b1:yes, ship it]", b.sent)
	}
}

func TestGoCanBeExtendedWithCustomTabViaCombine(t *testing.T) {
	b := &fakeSenderBackend{
		snap: rex.Snapshot{
			Sessions: []rex.Session{{ID: "s1", Label: "demo"}},
			Panes:    []rex.Pane{{Session: "s1", Label: "demo", ID: "b1", Title: "agent-1", Status: rex.Working}},
		},
		capture: "working...\n",
	}
	custom := popup.Popup{
		Noun: "questions",
		Tabs: []popup.Tab{{Name: "Questions", Empty: "No pending questions."}},
		Load: func(int, func([]popup.Row)) ([]popup.Row, error) {
			return []popup.Row{{ID: "q1", Title: "Ship v0.1?", Data: "question-1"}}, nil
		},
		Fetch: func(r popup.Row) (any, error) { return "preview:" + r.Data.(string), nil },
	}

	extended := popup.Combine(pickers.Go(b, pickers.Options{Home: t.TempDir()}, pickers.TabAgents), custom)
	if len(extended.Tabs) != 5 || extended.Start != pickers.TabAgents || extended.Tabs[4].Name != "Questions" {
		t.Fatalf("extended Go = %d tabs, start=%d", len(extended.Tabs), extended.Start)
	}
	qRow := mustLoadRow(t, extended, 4)
	if prev, err := extended.Fetch(qRow); err != nil || prev != "preview:question-1" {
		t.Fatalf("Questions preview = %#v (%v)", prev, err)
	}
	agRow := mustLoadRow(t, extended, pickers.TabAgents)
	if prev, err := extended.Fetch(agRow); err != nil || !strings.Contains(string(prev.(popup.Screen)), "working...") {
		t.Fatalf("Agents preview = %#v (%v)", prev, err)
	}
}
