package tui

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/charmbracelet/glamour"
	gansi "github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/lipgloss"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/rjbs/loosethreads/internal/thread"
)

// The reader.  Enter (or the right arrow) on the list opens the selected
// thread across the whole screen: its title and a line of metadata pinned
// at the top, and below them its body rendered as Markdown, in a viewport
// that the arrow keys scroll.  Esc (or the left arrow) returns to the list.
// The list was once beside the reader at all widths that could hold both,
// but at half width the list truncated titles and the reader wrapped
// bodies into a narrow column, so neither was good to look at.

// maxTextWidth is the widest the reader sets prose, its title, and its
// comment dividers, however wide the terminal: lines much longer than
// this are tiring to read.  Tables may use the full width.
const maxTextWidth = 80

// isReaderExit reports whether key leaves the reader for the list.
func isReaderExit(key string) bool { return key == "esc" || key == "left" }

// readerHeader is the part of the reader that does not scroll: the title,
// wrapped to width, and a line of metadata.
func (m *Model) readerHeader(t *thread.Thread, width int) string {
	th := m.theme
	width = min(width, maxTextWidth)
	title := th.DetailTitle.Width(width).Render(t.Title())

	parts := []string{thread.Suffix(t.ID), string(t.State)}
	parts = append(parts, createdBy(t, "2006-01-02 15:04"))
	if t.Closed != nil {
		parts = append(parts, string(t.State)+" "+t.Closed.Local().Format("2006-01-02 15:04"))
	}
	meta := strings.Join(parts, " · ")
	if m.detail.TotalLineCount() > m.detail.Height {
		pct := fmt.Sprintf("%d%%", int(m.detail.ScrollPercent()*100+0.5))
		if gap := width - lipgloss.Width(meta) - lipgloss.Width(pct); gap >= 2 {
			meta += strings.Repeat(" ", gap) + pct
		}
	}
	return title + "\n" + th.Meta.Render(truncate(meta, width))
}

// createdBy is when t was created, in layout, and by whom if known:
// "created 2026-11-07 by agent".
func createdBy(t *thread.Thread, layout string) string {
	s := "created " + t.Created.Local().Format(layout)
	if t.Origin != "" {
		s += " by " + string(t.Origin)
	}
	return s
}

// readerHeaderRows is how many rows the reader's fixed header takes,
// including the blank line below it.
func (m *Model) readerHeaderRows(t *thread.Thread) int {
	if t == nil {
		return 0
	}
	return lipgloss.Height(m.readerHeader(t, m.readerWidth())) + 1
}

// readerWidth is the width of the reader's text, less a column of left
// padding.
func (m *Model) readerWidth() int { return max(m.width-1, 1) }

// readerView renders the reader for the selected thread.
func (m *Model) readerView() string {
	t := m.selected()
	if t == nil {
		return ""
	}
	w := m.readerWidth()
	return lipgloss.NewStyle().PaddingLeft(1).Render(
		m.readerHeader(t, w) + "\n\n" + m.detail.View())
}

// openReader opens the reader on the selected thread, if there is one.
func (m *Model) openReader() {
	if m.selected() != nil {
		m.reading = true
	}
}

// closeReader returns to the list.
func (m *Model) closeReader() { m.reading = false }

// scrollDetail handles the keys that scroll the detail pane, reporting
// whether key was one of them.
func (m *Model) scrollDetail(key string) bool {
	switch key {
	case "up":
		m.detail.ScrollUp(1)
	case "down":
		m.detail.ScrollDown(1)
	case "pgup":
		m.detail.PageUp()
	case "pgdown", " ":
		m.detail.PageDown()
	case "home":
		m.detail.GotoTop()
	case "end":
		m.detail.GotoBottom()
	default:
		return false
	}
	return true
}

// syncDetail brings the reader's viewport up to date with the selection
// and the layout.  It runs after every update.  A newly selected thread is
// shown from the top; the same thread, reloaded or resized, keeps its
// place as far as it can.
func (m *Model) syncDetail() {
	if !m.reading {
		return
	}
	t := m.selected()
	if t == nil {
		m.closeReader()
		return
	}
	w := m.readerWidth()
	m.detail.Width = w
	m.detail.Height = max(m.bodyHeight()-m.readerHeaderRows(t), 1)
	m.detail.SetContent(m.detailContent(t, w))
	if t.ID != m.detailID {
		m.detail.GotoTop()
		m.detailID = t.ID
	}
}

// detailContent renders the body of t, less its title line, for a reader
// width cells wide.  Prose is set no wider than maxTextWidth.
func (m *Model) detailContent(t *thread.Thread, width int) string {
	_, rest, _ := strings.Cut(strings.TrimLeft(t.Body, "\n"), "\n")
	body := m.renderBody(rest, width)
	if body == "" {
		body = m.theme.Meta.Render("(no body)")
	}
	return body
}

// commentHeader matches the line Thread.Append puts before each comment.
var commentHeader = regexp.MustCompile(`(?m)^\*\*(\d{4}-\d\d-\d\d \d\d:\d\d) \(([^)\n]*)\):\*\*[ \t]*$`)

// renderBody renders a thread body (less its title line) as Markdown.
// Comments added by Thread.Append are split out and each rendered after a
// divider of our own, rather than as the bold line glamour would make of
// their headers.  Results are cached by body and width, since moving
// through the list re-renders whatever is selected.
func (m *Model) renderBody(body string, width int) string {
	key := mdKey{body, width}
	if s, ok := m.mdCache[key]; ok {
		return s
	}

	var parts []string
	add := func(md string) {
		if strings.TrimSpace(md) == "" {
			return
		}
		parts = append(parts, m.renderMarkdown(md, width))
	}
	pos := 0
	for _, loc := range commentHeader.FindAllStringSubmatchIndex(body, -1) {
		add(body[pos:loc[0]])
		parts = append(parts, m.divider(body[loc[2]:loc[3]], body[loc[4]:loc[5]], width))
		pos = loc[1]
	}
	add(body[pos:])

	s := strings.Join(parts, "\n\n")
	if len(m.mdCache) > 500 {
		m.mdCache = map[mdKey]string{}
	}
	m.mdCache[key] = s
	return s
}

type mdKey struct {
	body  string
	width int
}

// divider is the rule drawn above a comment, naming when and by whom.
func (m *Model) divider(when, who string, width int) string {
	width = min(width, maxTextWidth)
	label := "── " + when + " · " + who + " "
	return m.theme.DetailLabel.Render(label + strings.Repeat("─", max(width-lipgloss.Width(label), 0)))
}

// renderMarkdown renders md with glamour and wraps it to width, or
// returns it wrapped but otherwise as written if glamour fails, so that a
// body is never hidden by a rendering problem.
//
// Glamour is asked not to wrap prose, because its wrapping is poor: it
// breaks paragraphs at hyphens (so "-scope" can end up alone at the start
// of a line), sometimes overruns the width by a cell or two, and then
// wraps the whole document a second time at punctuation.  wrapRendered
// does it instead.  Tables are the exception; see splitTables.
// -- claude, 2026-11-10
func (m *Model) renderMarkdown(md string, width int) string {
	var out []string
	for _, part := range splitTables(md) {
		if strings.TrimSpace(part.text) == "" {
			continue
		}
		var s string
		if part.table {
			s = trimBlankLines(m.glamour(part.text, width, width))
		} else {
			w := min(width, maxTextWidth)
			s = wrapRendered(m.glamour(part.text, 0, w), w)
		}
		out = append(out, s)
	}
	return strings.Join(out, "\n\n")
}

// glamour renders md with glamour wrapping at wrap (or not at all, if
// wrap is 0), or returns md as written if glamour fails.  Failures are
// wrapped to width, since nothing else will wrap them.
func (m *Model) glamour(md string, wrap, width int) string {
	r, ok := m.renderers[wrap]
	if !ok {
		var err error
		r, err = glamour.NewTermRenderer(
			glamour.WithStyles(markdownStyle(m.theme)),
			glamour.WithWordWrap(wrap),
			glamour.WithColorProfile(lipgloss.ColorProfile()),
		)
		if err != nil {
			return wrapRendered(md, width)
		}
		m.renderers[wrap] = r
	}
	out, err := r.Render(md)
	if err != nil {
		return wrapRendered(md, width)
	}
	return strings.Trim(out, "\n")
}

// trimBlankLines drops the lines at either end of s that hold nothing
// but spaces and styling, as glamour puts above a table.
func trimBlankLines(s string) string {
	lines := strings.Split(s, "\n")
	blank := func(l string) bool { return strings.TrimSpace(xansi.Strip(l)) == "" }
	for len(lines) > 0 && blank(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && blank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

// hangingPrefix matches what begins a rendered line and should hang to
// the left of its continuation lines: indentation, blockquote bars, and a
// list item's bullet, number, or checkbox.
var hangingPrefix = regexp.MustCompile(`^[ │]*(?:(?:•|\d+\.|\[[ ✓]\]) +)?`)

// wrapRendered wraps each line of s, which may hold ANSI styling, to width
// cells, breaking only at spaces.  A line's continuation lines are
// indented to where its text began, keeping any blockquote bars, so that a
// list item's text lines up under its first word.
func wrapRendered(s string, width int) string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimRight(line, " ")
		if xansi.StringWidth(line) <= width {
			out = append(out, line)
			continue
		}
		n := lipgloss.Width(hangingPrefix.FindString(xansi.Strip(line)))
		if n > width/2 {
			n = 0 // a deep indent would leave too little room; don't hang
		}
		head, rest := xansi.Cut(line, 0, n), xansi.TruncateLeft(line, n, "")
		indent := strings.Map(func(r rune) rune {
			if r == '│' {
				return r
			}
			return ' '
		}, xansi.Strip(head))
		for i, l := range fill(rest, width-n) {
			if i == 0 {
				out = append(out, head+l)
			} else {
				out = append(out, indent+l)
			}
		}
	}
	return strings.Join(out, "\n")
}

// fill breaks s, which may hold ANSI styling, into lines of at most width
// cells, greedily, at spaces only.  A word wider than width gets a line of
// its own, cut into pieces.
func fill(s string, width int) []string {
	var lines []string
	var line string
	for _, word := range strings.Split(s, " ") {
		if xansi.Strip(word) == "" {
			continue // a run of spaces, or styling around nothing
		}
		switch w := xansi.StringWidth(word); {
		case line == "" && w <= width:
			line = word
		case line != "" && xansi.StringWidth(line)+1+w <= width:
			line += " " + word
		default:
			if line != "" {
				lines = append(lines, line)
				line = ""
			}
			if w <= width {
				line = word
				continue
			}
			pieces := strings.Split(xansi.Hardwrap(word, width, false), "\n")
			lines = append(lines, pieces[:len(pieces)-1]...)
			line = pieces[len(pieces)-1]
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

// resetRendering drops the renderers and cached output, for a theme change.
func (m *Model) resetRendering() {
	m.renderers = map[int]*glamour.TermRenderer{}
	m.mdCache = map[mdKey]string{}
}

// markdownStyle builds a glamour style from the theme's detail pane
// styles, so rendered bodies match the rest of the browser.  It has no
// margins, since the pane provides them.
func markdownStyle(th Theme) gansi.StyleConfig {
	body := primitive(th.DetailBody)
	label := primitive(th.DetailLabel)
	title := primitive(th.DetailTitle)
	title.Bold = boolPtr(true)
	key := primitive(th.FooterKey)
	meta := primitive(th.Meta)
	zero := uint(0)

	heading := func(prefix string) gansi.StyleBlock {
		p := title
		p.Prefix = prefix
		return gansi.StyleBlock{StylePrimitive: p}
	}
	link := key
	link.Underline = boolPtr(true)

	// Code blocks keep the syntax colors of glamour's dark style; the
	// themes all assume a dark background.  -- claude, 2026-11-08
	codeBlock := styles.DarkStyleConfig.CodeBlock
	codeBlock.Margin = &zero

	return gansi.StyleConfig{
		Document:      gansi.StyleBlock{StylePrimitive: body, Margin: &zero},
		BlockQuote:    gansi.StyleBlock{StylePrimitive: meta, Indent: uintPtr(1), IndentToken: strPtr("│ ")},
		List:          gansi.StyleList{LevelIndent: 2},
		Heading:       gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{BlockSuffix: "\n"}},
		H1:            heading("# "),
		H2:            heading("## "),
		H3:            heading("### "),
		H4:            heading("#### "),
		H5:            heading("##### "),
		H6:            heading("###### "),
		Strikethrough: gansi.StylePrimitive{CrossedOut: boolPtr(true)},
		Emph:          gansi.StylePrimitive{Italic: boolPtr(true)},
		Strong:        gansi.StylePrimitive{Bold: boolPtr(true)},
		HorizontalRule: gansi.StylePrimitive{
			Color: meta.Color, Faint: meta.Faint, Format: "\n────────\n",
		},
		Item:        gansi.StylePrimitive{BlockPrefix: "• "},
		Enumeration: gansi.StylePrimitive{BlockPrefix: ". "},
		Task:        gansi.StyleTask{Ticked: "[✓] ", Unticked: "[ ] "},
		Link:        link,
		LinkText:    gansi.StylePrimitive{Bold: boolPtr(true)},
		ImageText:   gansi.StylePrimitive{Format: "Image: {{.text}} →"},
		Code:        gansi.StyleBlock{StylePrimitive: label},
		CodeBlock:   codeBlock,
		Table: gansi.StyleTable{
			CenterSeparator: strPtr("┼"), ColumnSeparator: strPtr("│"), RowSeparator: strPtr("─"),
		},
		DefinitionDescription: gansi.StylePrimitive{BlockPrefix: "\n• "},
	}
}

// primitive converts the parts of a lipgloss style that glamour can use:
// the foreground color and the bold, faint, and italic attributes.
func primitive(s lipgloss.Style) gansi.StylePrimitive {
	var p gansi.StylePrimitive
	if c, ok := s.GetForeground().(lipgloss.Color); ok && c != "" {
		p.Color = strPtr(string(c))
	}
	if s.GetBold() {
		p.Bold = boolPtr(true)
	}
	if s.GetFaint() {
		p.Faint = boolPtr(true)
	}
	if s.GetItalic() {
		p.Italic = boolPtr(true)
	}
	return p
}

func boolPtr(b bool) *bool    { return &b }
func strPtr(s string) *string { return &s }
func uintPtr(u uint) *uint    { return &u }
