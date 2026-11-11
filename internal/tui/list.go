package tui

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/lipgloss"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/rjbs/loosethreads/internal/thread"
)

// The thread list.  The list component keeps the items, the selection,
// and the filter, but we draw it ourselves, because the selected row
// grows to show a line of metadata and the start of the body, and the
// component insists that every row be the same height.  Each row is
//
//	┃ ✓ asug    Thread ordering and priority                    2mo
//
// with the id in a column of its own at the left, so that it is never
// truncated and every title starts at the same column, and the thread's
// age at the right edge.

// previewLines is how many lines of the body the selected row shows.
const previewLines = 2

// scrollList keeps listTop, the index of the first visible row, such that
// the selected row and its expansion are wholly on screen, scrolling no
// further than that requires.  It runs after every update.
func (m *Model) scrollList() {
	items := m.list.VisibleItems()
	h := m.listRows()
	sel := m.list.Index()
	if len(items) == 0 {
		m.listTop = 0
		return
	}
	rows := func(from, to int) int { // rows taken by items from..to inclusive
		n := to - from + 1
		if from <= sel && sel <= to {
			n += len(m.expansion(items[sel].(threadItem).t))
		}
		return n
	}
	top := min(m.listTop, sel)
	for top < sel && rows(top, sel) > h {
		top++
	}
	// After a reload or a resize there may be room to show more of what
	// is above, so pull the list down rather than leave the bottom bare.
	for top > 0 && rows(top-1, len(items)-1) <= h {
		top--
	}
	m.listTop = top
}

// listRows is how many rows the list's items get: the body, less any
// warning box and the filter line.
func (m *Model) listRows() int {
	h := m.bodyHeight() - m.warningHeight()
	if m.list.FilterState() != list.Unfiltered {
		h--
	}
	return max(h, 1)
}

// threadListView draws the thread list.
func (m *Model) threadListView() string {
	th := m.theme
	l := m.list
	var lines []string
	switch l.FilterState() {
	case list.Filtering:
		lines = append(lines, truncate(l.FilterInput.View(), m.width))
	case list.FilterApplied:
		lines = append(lines, truncate(th.Prompt.Render(l.FilterInput.Prompt+l.FilterValue())+
			th.Meta.Render("  (ctrl-/ to clear)"), m.width))
	}

	items := l.VisibleItems()
	switch {
	case len(items) == 0 && l.FilterState() != list.Unfiltered:
		lines = append(lines, th.Meta.Render("  no threads match"))
	case len(items) == 0 && m.showClosed:
		lines = append(lines, th.Meta.Render("  no threads"))
	case len(items) == 0:
		lines = append(lines, th.Meta.Render("  no open threads"))
	}

	idW := m.idWidth()
	h := m.listRows()
	for i := m.listTop; i < len(items) && h > 0; i++ {
		t := items[i].(threadItem).t
		sel := i == l.Index()
		row := []string{m.threadRow(t, sel, idW)}
		if sel {
			indent := strings.Repeat(" ", m.titleColumn(idW))
			for _, e := range m.expansion(t) {
				row = append(row, indent+th.Meta.Render(e))
			}
		}
		for _, r := range row {
			if h == 0 {
				break
			}
			r = truncate(r, m.width)
			if sel && th.FullRow {
				r = th.RowBackground.Width(m.width).Render(r)
			}
			lines = append(lines, r)
			h--
		}
	}
	return strings.Join(lines, "\n")
}

// idWidth is the width of the id column: the longest id suffix among the
// project's threads.  Older ids are shorter than newer ones.
func (m *Model) idWidth() int {
	w := 4
	for _, t := range m.threads {
		w = max(w, len(thread.Suffix(t.ID)))
	}
	return w
}

// titleColumn is the column where titles start, for an id column idW wide.
func (m *Model) titleColumn(idW int) int {
	return lipgloss.Width(m.theme.Cursor) + 2 + idW + 2 // cursor, glyph and space, id, gap
}

// threadRow renders t's row in the list.
func (m *Model) threadRow(t *thread.Thread, sel bool, idW int) string {
	th := m.theme

	cursor := strings.Repeat(" ", lipgloss.Width(th.Cursor))
	if sel {
		cursor = th.CursorStyle.Render(th.Cursor)
	}
	glyph := " "
	switch t.State {
	case thread.Done:
		glyph = th.DoneStyle.Render(th.DoneGlyph)
	case thread.Abandoned:
		glyph = th.AbandonStyle.Render(th.AbandonGlyph)
	}

	id := fmt.Sprintf("%-*s", idW, thread.Suffix(t.ID))
	age := ago(m.now().Sub(t.Created))
	titleW := m.width - m.titleColumn(idW) - 2 - lipgloss.Width(age)
	title := elide(t.Title(), max(titleW, 1))
	gap := strings.Repeat(" ", max(titleW-lipgloss.Width(title), 0)+2)

	titleStyle, metaStyle := th.Normal, th.Meta
	switch {
	case !t.IsOpen():
		titleStyle = th.Closed
	case sel:
		titleStyle, metaStyle = th.Selected, th.SelectedMeta
	}
	return cursor + glyph + " " + metaStyle.Render(id) + "  " +
		titleStyle.Render(title) + gap + metaStyle.Render(age)
}

// expansion is the lines shown below the selected row: who recorded the
// thread and how much discussion it has had, and then the start of the
// body, wrapped to the width left of the title column.
func (m *Model) expansion(t *thread.Thread) []string {
	width := max(m.width-m.titleColumn(m.idWidth())-2, 10)
	now := m.now()

	var facts []string
	if t.Origin != "" {
		facts = append(facts, "by "+string(t.Origin))
	}
	facts = append(facts, "created "+t.Created.Local().Format("2006-01-02"))
	if t.Closed != nil {
		facts = append(facts, fmt.Sprintf("%s %s ago", t.State, ago(now.Sub(*t.Closed))))
	}
	comments := commentHeader.FindAllStringSubmatch(t.Body, -1)
	switch len(comments) {
	case 0:
	case 1:
		facts = append(facts, "1 comment")
	default:
		facts = append(facts, fmt.Sprintf("%d comments", len(comments)))
	}
	if n := len(comments); n > 0 {
		if when, err := time.ParseInLocation("2006-01-02 15:04", comments[n-1][1], time.Local); err == nil {
			facts[len(facts)-1] += fmt.Sprintf(", last %s ago", ago(now.Sub(when)))
		}
	}
	lines := []string{elide(strings.Join(facts, " · "), width)}

	if text := strings.Join(strings.Fields(preview(t.Body)), " "); text != "" {
		wrapped := strings.Split(xansi.Wordwrap(text, width, ""), "\n")
		if len(wrapped) > previewLines {
			wrapped = wrapped[:previewLines]
			wrapped[previewLines-1] = xansi.Truncate(wrapped[previewLines-1]+" …", width, "…")
		}
		lines = append(lines, wrapped...)
	}
	return lines
}

// markup matches the Markdown that would only be noise in a one-line
// preview: emphasis, code ticks, and heading and list markers.
var markup = regexp.MustCompile("(?m)\\*\\*|__|`|^\\s*(#+|[-*+]|\\d+\\.)\\s+")

// preview is the text of a thread's body below the title and above the
// first comment, with the noisier Markdown removed.
func preview(body string) string {
	_, rest, _ := strings.Cut(strings.TrimLeft(body, "\n"), "\n")
	if loc := commentHeader.FindStringIndex(rest); loc != nil {
		rest = rest[:loc[0]]
	}
	return markup.ReplaceAllString(rest, "")
}

// ago is a short form of a duration for the list: "5m", "3h", "12d",
// "4mo", "2y".
func ago(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm", max(int(d.Minutes()), 0))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 60*24*time.Hour:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	case d < 2*365*24*time.Hour:
		return fmt.Sprintf("%dmo", int(d.Hours()/24/30))
	}
	return fmt.Sprintf("%dy", int(d.Hours()/24/365))
}
