package tui

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/charmbracelet/glamour"
	gansi "github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/lipgloss"

	"github.com/rjbs/loosethreads/internal/thread"
)

// The reader.  The detail pane shows the selected thread's metadata, its
// title, and its body rendered as Markdown, in a viewport that the arrow
// keys scroll.  At minDetailWidth and wider it is always shown, beside the
// list.  Narrower, enter opens it: readerWidth columns beside the list, or
// the whole width when that would leave the list too little room.

const (
	readerWidth        = 50
	minReaderSideWidth = 70
)

// threadPanes returns the widths of the thread list and the detail pane
// in the threads view.  Either may be zero, meaning it is not shown.
func (m *Model) threadPanes() (listW, detailW int) {
	switch {
	case m.width >= minDetailWidth:
		listW = m.width / 2
		return listW, m.width - listW - 1
	case !m.reading:
		return m.width, 0
	case m.width >= minReaderSideWidth:
		return m.width - readerWidth - 1, readerWidth
	default:
		return 0, m.width
	}
}

// detailVisible reports whether the threads view is showing the detail
// pane, which is when the scrolling keys go to it rather than the list.
func (m *Model) detailVisible() bool {
	_, w := m.threadPanes()
	return w > 0
}

// detailInner is the size of the text area inside the detail pane.
func (m *Model) detailInner() (w, h int) {
	_, w = m.threadPanes()
	h = m.bodyHeight()
	if m.theme.Panes {
		return max(w-2-m.theme.PanePadding, 1), max(h-2, 1)
	}
	return max(w-1, 1), h // less a column of left padding
}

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

// syncDetail brings the detail viewport up to date with the selection and
// the layout.  It runs after every update.  A newly selected thread is
// shown from the top; the same thread, reloaded or resized, keeps its
// place as far as it can.
func (m *Model) syncDetail() {
	if !m.detailVisible() {
		return
	}
	w, h := m.detailInner()
	m.detail.Width, m.detail.Height = w, h
	t := m.selected()
	id := ""
	if t != nil {
		id = t.ID
	}
	m.detail.SetContent(m.detailContent(t, w))
	if id != m.detailID {
		m.detail.GotoTop()
		m.detailID = id
	}
}

// detailTitle is the detail pane's frame title, with how far down it is
// scrolled when there is more than fits.
func (m *Model) detailTitle() string {
	if m.detail.TotalLineCount() <= m.detail.Height {
		return "detail"
	}
	return fmt.Sprintf("detail %d%%", int(m.detail.ScrollPercent()*100+0.5))
}

// detailContent renders t for a pane width cells wide.
func (m *Model) detailContent(t *thread.Thread, width int) string {
	if t == nil {
		return ""
	}
	th := m.theme
	var b strings.Builder
	row := func(label, value string) {
		fmt.Fprintf(&b, "%s %s\n", th.DetailLabel.Render(label), th.DetailBody.Render(value))
	}
	row("id:     ", t.ID)
	row("state:  ", string(t.State))
	row("created:", t.Created.Format("2006-01-02 15:04"))
	if t.Closed != nil {
		row("closed: ", t.Closed.Format("2006-01-02 15:04"))
	}
	if t.Origin != "" {
		row("origin: ", string(t.Origin))
	}
	if t.Session != "" {
		row("session:", t.Session)
	}
	b.WriteString("\n")
	title, rest, _ := strings.Cut(strings.TrimLeft(t.Body, "\n"), "\n")
	b.WriteString(th.DetailTitle.Render(title))
	if body := m.renderBody(rest, width); body != "" {
		b.WriteString("\n\n" + body)
	}
	return lipgloss.NewStyle().Width(width).Render(b.String())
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
	label := "── " + when + " · " + who + " "
	return m.theme.DetailLabel.Render(label + strings.Repeat("─", max(width-lipgloss.Width(label), 0)))
}

// renderMarkdown renders md with glamour, or returns it as written if
// glamour fails, so that a body is never hidden by a rendering problem.
func (m *Model) renderMarkdown(md string, width int) string {
	r, ok := m.renderers[width]
	if !ok {
		var err error
		r, err = glamour.NewTermRenderer(
			glamour.WithStyles(markdownStyle(m.theme)),
			glamour.WithWordWrap(width),
			glamour.WithColorProfile(lipgloss.ColorProfile()),
		)
		if err != nil {
			return md
		}
		m.renderers[width] = r
	}
	out, err := r.Render(md)
	if err != nil {
		return md
	}
	return strings.Trim(out, "\n")
}

// resetRendering drops cached renderers and output, for a theme change.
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
