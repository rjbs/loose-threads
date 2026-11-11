package tui

import (
	"bytes"

	"github.com/yuin/goldmark"
	gast "github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

// Tables.  The reader wraps prose itself (see renderMarkdown), but a
// table's rows are not prose: reflowed, they come apart.  Glamour fits a
// table to a width by wrapping inside its cells, so tables are cut out of
// the Markdown and rendered by glamour at the full width, and only the
// prose between them goes through wrapRendered.

// mdPart is a run of Markdown that is either prose or one table.
type mdPart struct {
	text  string
	table bool
}

var tableParser = goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser()

// splitTables cuts md into prose and tables, in order.  Only tables at
// the top level are cut out; one inside a list or a quotation stays with
// its prose.
func splitTables(md string) []mdPart {
	src := []byte(md)
	doc := tableParser.Parse(text.NewReader(src))
	var parts []mdPart
	pos := 0
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		if n.Kind() != extast.KindTable {
			continue
		}
		start, stop, ok := tableSpan(n)
		if !ok || start < pos {
			continue
		}
		start = bytes.LastIndexByte(src[:start], '\n') + 1
		if i := bytes.IndexByte(src[stop:], '\n'); i >= 0 {
			stop += i + 1
		} else {
			stop = len(src)
		}
		parts = append(parts, mdPart{md[pos:start], false}, mdPart{md[start:stop], true})
		pos = stop
	}
	return append(parts, mdPart{md[pos:], false})
}

// tableSpan finds the first and last source bytes of a table, which
// goldmark does not record for the table itself, from those of its
// cells.  ok is false if no cell has any.
func tableSpan(table gast.Node) (start, stop int, ok bool) {
	start = -1
	gast.Walk(table, func(n gast.Node, entering bool) (gast.WalkStatus, error) {
		if !entering || n.Kind() != extast.KindTableCell {
			return gast.WalkContinue, nil
		}
		lines := n.Lines()
		for i := 0; i < lines.Len(); i++ {
			seg := lines.At(i)
			if start < 0 || seg.Start < start {
				start = seg.Start
			}
			stop = max(stop, seg.Stop)
		}
		return gast.WalkSkipChildren, nil
	})
	return start, stop, start >= 0
}
