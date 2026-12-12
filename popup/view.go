// Popup frame rendering: list delegate, header tabs, split body panes, and footer keys.
package popup

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// delegate draws every row of a popup the same height: two full lines, or
// one when the popup asks for it. The list can't mix heights.
type delegate struct {
	oneLine bool
	accent  lipgloss.Style
}

func (d delegate) Height() int {
	if d.oneLine {
		return 1
	}
	return 2
}

func (delegate) Spacing() int { return 1 }

func (delegate) Update(tea.Msg, *list.Model) tea.Cmd { return nil }

func (d delegate) Render(w io.Writer, m list.Model, index int, item list.Item) {
	r := item.(Row)
	bar, title := "  ", lipgloss.NewStyle()
	if index == m.Index() {
		bar, title = d.accent.Render("│ "), d.accent.Bold(true)
	}
	// Title and Tag on the first line, Detail and Qualifier on the second,
	// each pair pushed to the edges.
	tag := r.Tag.String()
	if d.oneLine && r.Qualifier != "" {
		tag = strings.TrimSpace(tag + " " + Dim.Render(fmt.Sprintf("%4s", r.Qualifier)))
	}
	tw := max(0, m.Width()-2-lipgloss.Width(tag)-1) // bar, tag and its space
	t := ansi.Truncate(r.Title, tw, "…")
	matches := slices.DeleteFunc(slices.Clone(m.MatchesForItem(index)), func(i int) bool { return i >= len([]rune(t)) })
	line1 := bar + lipgloss.StyleRunes(t, matches, title.Underline(true), title) +
		strings.Repeat(" ", max(0, tw-ansi.StringWidth(t)+1)) + tag
	if m.Width() > 0 {
		line1 = ansi.Truncate(line1, m.Width(), "…")
	}
	if d.oneLine {
		_, _ = fmt.Fprint(w, line1)
		return
	}
	qualifier := Dim.Render(r.Qualifier)
	dw := max(0, m.Width()-2-lipgloss.Width(qualifier)-1)
	detail := ansi.Truncate(r.Detail, dw, "…")
	line2 := bar + Dim.Render(detail) +
		strings.Repeat(" ", max(0, dw-ansi.StringWidth(detail)+1)) + qualifier
	if m.Width() > 0 {
		line2 = ansi.Truncate(line2, m.Width(), "…")
	}
	_, _ = fmt.Fprint(w, line1+"\n"+line2)
}

func (m frame) view() string {
	if m.w == 0 || m.h == 0 {
		return "" // the first frame comes before the terminal size
	}
	if m.h == 1 {
		return m.renderHeader()
	}
	if m.h <= m.headerH()+m.footerH() {
		lines := strings.Split(m.renderHeader()+"\n"+m.renderFooter(), "\n")
		if len(lines) > m.h {
			lines = lines[:m.h]
		}
		return strings.Join(lines, "\n")
	}
	setup := ""
	if m.showArt() {
		setup = m.art.Setup
	}
	// The image rides on the boxes' top border, a line that changes only with
	// the size, so the terminal gets it again only after a resize repaints.
	return m.renderHeader() + "\n" + setup + m.renderBody() + "\n" + m.renderFooter()
}

func (m frame) tabCount(i int) string {
	if !m.tabs[i].showsRows() {
		return ""
	}
	n := strconv.Itoa(len(m.lists[i].Items()))
	if m.tabs[i].busy() {
		return Dim.Render(" ("+n+" ") + m.spin.View() + Dim.Render(")")
	}
	return Dim.Render(" (" + n + ")")
}

func (m frame) renderHeader() string {
	tabs := make([]string, len(m.p.Tabs))
	for i, t := range m.p.Tabs {
		style := Dim
		if i == m.active {
			style = m.accent.Bold(true)
		}
		tabs[i] = style.Render(t.Name) + m.tabCount(i)
	}
	// On a narrow screen the tabs before the active one give way to it, so
	// it stays in view.
	artCols := 0
	if m.showArt() {
		artCols = m.art.Cols
	}
	room, first := max(1, m.w-artCols-2), 0
	from := func(first, last int) string {
		lead := " "
		if first > 0 {
			lead = Dim.Render(" … ")
		}
		return lead + strings.Join(tabs[first:last], Dim.Render(" | "))
	}
	for first < m.active && lipgloss.Width(from(first, m.active+1)) > room {
		first++
	}
	header := ansi.Truncate(from(first, len(tabs)), min(m.w, room), "…")
	if m.showArt() {
		header = lipgloss.JoinHorizontal(lipgloss.Center, lipgloss.NewStyle().Width(max(0, m.w-m.art.Cols-1)).Render(header), m.art.Cells)
	}
	return header
}

func (m frame) renderBody() string {
	lw, bodyH := m.leftW(), max(0, m.h-m.headerH()-m.footerH())
	if lw < 4 || bodyH < 2 {
		return strings.Repeat("\n", max(0, bodyH-1))
	}
	left := box.Width(lw - 2).Height(bodyH - 2).MaxWidth(lw).MaxHeight(bodyH).Render(m.listPane(lw-4, bodyH-2))
	r, ok := m.selected()
	details := m.vp.View()
	if head := m.detailHead(r, ok, m.rightW(), m.detailsSlow(r)); head != "" {
		details = head + "\n" + details
	}
	right := box.Width(m.rightW() + 2).Height(bodyH - 2).MaxWidth(m.rightW() + 4).MaxHeight(bodyH).Render(details)
	if m.narrow() && m.phone == phoneDetails {
		return right
	}
	if !m.sideBySide() {
		return left
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)
}

func centerLines(w, h int, lines ...string) string {
	for i, line := range lines {
		lines[i] = lipgloss.NewStyle().Width(w).Align(lipgloss.Center).Render(line) // a line wider than the list would widen every line
	}
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, lipgloss.JoinVertical(lipgloss.Center, lines...))
}

func (m frame) listPane(w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	l, t := m.lists[m.active], m.tabs[m.active]
	// A tab that has shown no rows yet is still waiting, even when a load
	// showed it an empty list, so only a finished load says it's empty.
	waiting := !t.showsRows() || len(l.Items()) == 0 && t.busy()
	switch {
	case t.showsErr():
		return centerLines(w, h, Red.Render("Could not load "+m.p.Noun), "", Dim.Width(max(1, w-4)).Align(lipgloss.Center).Render(t.err.Error()), "", Dim.Render("^r to retry"))
	case waiting && !slow(m.started):
		return ""
	case waiting:
		return centerLines(w, h, m.spin.View()+Dim.Render(" loading "+m.p.Noun))
	case len(l.Items()) == 0:
		return m.emptyPane(w, h)
	}
	return m.listFilterLine(w) + "\n\n" + l.View()
}

func (m frame) emptyPane(w, h int) string {
	tab := m.p.Tabs[m.active]
	if tab.NoEmptyIcon {
		return centerLines(w, h, Dim.Render(tab.Empty))
	}
	return centerLines(w, h, Green.Render(cmp.Or(tab.EmptyIcon, "✓")), "", Dim.Render(tab.Empty))
}

func (m frame) listFilterLine(w int) string {
	l, t := m.lists[m.active], m.tabs[m.active]
	filter, count := Dim.Render("/ type to filter"), ""
	if query := l.FilterValue(); query != "" {
		filter = m.accent.Render("/ ") + query
		count = Dim.Render(fmt.Sprintf("%d of %d", len(l.VisibleItems()), len(l.Items())))
		if t.busy() {
			count += " " + m.spin.View()
		}
	}
	gap := strings.Repeat(" ", max(0, w-lipgloss.Width(filter)-lipgloss.Width(count)))
	return ansi.Truncate(filter+gap+count, w, "…")
}

func (m frame) renderFooter() string {
	switch m.foot.state {
	case asking:
		return ansi.Truncate(" "+m.accent.Render("›")+" "+m.input.View(), m.w, "")
	case notice:
		return ansi.Truncate(" "+m.accent.Render("›")+" "+m.foot.text, m.w, "…")
	}
	var parts []string
	for _, k := range m.footerKeys() {
		parts = append(parts, Dim.Bold(true).Render(k[0])+" "+Dim.Render(k[1]))
	}
	return m.wrapFooter(parts)
}

func (m frame) escHelp() string {
	if m.lists[m.active].FilterValue() != "" {
		return "clear"
	}
	if m.over {
		return "back"
	}
	return "quit"
}

func (m frame) footerKeys() [][2]string {
	esc := m.escHelp()
	detailsAlone := m.narrow() && m.phone == phoneDetails
	keys := [][2]string{{"↑↓", "move"}, {"tab", "switch"}}
	if detailsAlone {
		keys, esc = [][2]string{{"esc", "back"}, {"↑↓", "move"}, {"tab", "switch"}}, ""
	} else if m.narrow() {
		keys = append(keys, [2]string{"→", "details"})
	}
	if len(m.lists) == 1 {
		keys = slices.DeleteFunc(keys, func(k [2]string) bool { return k[0] == "tab" })
	}
	keys = m.appendActionKeys(keys, detailsAlone)
	if esc != "" {
		keys = append(keys, [2]string{"esc", esc})
	}
	return keys
}

func (m frame) appendActionKeys(keys [][2]string, detailsAlone bool) [][2]string {
	hasRefresh := false
	for _, a := range m.p.Actions {
		if m.works(a) {
			keys = append(keys, [2]string{strings.ReplaceAll(a.Key, "ctrl+", "^"), a.Help})
			hasRefresh = hasRefresh || a.Key == "ctrl+r"
		}
	}
	if !hasRefresh {
		keys = append(keys, [2]string{"^r", "refresh"})
	}
	if m.sideBySide() || detailsAlone {
		keys = append(keys, [2]string{"^d/^u", "scroll"})
	}
	return keys
}

func (m frame) wrapFooter(parts []string) string {
	sep := Dim.Render(" · ")
	if m.footerH() == 1 {
		return ansi.Truncate(" "+strings.Join(parts, sep), m.w, "…")
	}
	fit := 1 // the keys that fit on the first line, and the rest go on the second
	for fit < len(parts) && lipgloss.Width(" "+strings.Join(parts[:fit+1], sep)) <= m.w {
		fit++
	}
	return ansi.Truncate(" "+strings.Join(parts[:fit], sep), m.w, "…") + "\n" + ansi.Truncate(" "+strings.Join(parts[fit:], sep), m.w, "…")
}
