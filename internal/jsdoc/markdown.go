package jsdoc

import (
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// ParseMarkdown parses a Markdown file into a comment without tags, whose
// lines count from the start of the file.
//
// Unlike in a comment, a line that looks like a fence may not be one: in an
// HTML comment or in indented code it is not, and in a quote a fence comes
// after a ">". So the Markdown parser finds the code blocks.
func ParseMarkdown(source string) Comment {
	source = strings.ReplaceAll(source, "\r\n", "\n")
	src := []byte(source)
	lines := strings.Split(source, "\n")
	starts := make([]int, len(lines))
	for i := 1; i < len(lines); i++ {
		starts[i] = starts[i-1] + len(lines[i-1]) + 1
	}
	lineAt := func(pos int) int {
		return sort.Search(len(starts), func(i int) bool { return starts[i] > pos }) - 1
	}

	var sec Section
	next := 0                  // the first line that is in no block yet
	indented := map[int]bool{} // the lines on which indented code starts
	var headings []int         // the lines of the headings that are in no block yet
	flushText := func(end int) {
		for next < end && strings.TrimSpace(lines[next]) == "" {
			next++
		}
		if next >= end {
			return
		}
		s := strings.TrimRight(strings.Join(lines[next:end], "\n"), " \t\n")
		if !indented[next] {
			// Text of a list item, after a code block that is cut out of it,
			// must not become indented code.
			s = strings.TrimLeft(s, " \t")
		}
		b := Block{Kind: "text", Text: s, Line: next}
		for len(headings) > 0 && headings[0] < end {
			b.Headings = append(b.Headings, headings[0]-next)
			headings = headings[1:]
		}
		sec.Blocks = append(sec.Blocks, b)
	}

	root := goldmark.DefaultParser().Parse(text.NewReader(src))
	for n := root.FirstChild(); n != nil; n = n.NextSibling() {
		if n.Kind() == ast.KindHeading && n.Lines().Len() > 0 {
			headings = append(headings, lineAt(n.Lines().At(0).Start))
		}
	}
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if n.Kind() == ast.KindCodeBlock && n.Lines().Len() > 0 {
			indented[lineAt(n.Lines().At(0).Start)] = true
		}
		f, ok := n.(*ast.FencedCodeBlock)
		if !ok {
			return ast.WalkContinue, nil
		}
		content := f.Lines()
		var open int // the line of the opening fence
		var info string
		switch {
		case f.Info != nil:
			open = lineAt(f.Info.Segment.Start)
			info = strings.TrimSpace(string(f.Info.Segment.Value(src)))
		case content.Len() > 0:
			open = lineAt(content.At(0).Start) - 1
		default:
			// Nothing tells where it is, and it has nothing to show or run.
			return ast.WalkContinue, nil
		}
		flushText(open)
		var code strings.Builder
		for i := range content.Len() {
			seg := content.At(i)
			code.Write(seg.Value(src))
		}
		lang, attrs := normalizeInfo(info)
		sec.Blocks = append(sec.Blocks, Block{
			Kind:  "code",
			Text:  strings.TrimSuffix(code.String(), "\n"),
			Info:  info,
			Lang:  lang,
			Attrs: attrs,
			Line:  open + 1,
		})
		next = open + 1 + content.Len()
		// Without a closing fence, the block ends with what it is in.
		if next < len(lines) {
			if t := strings.TrimLeft(lines[next], " \t>"); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
				if strings.Trim(strings.TrimSpace(t), t[:1]) == "" {
					next++
				}
			}
		}
		return ast.WalkContinue, nil
	})
	flushText(len(lines))
	return Comment{Description: sec}
}
