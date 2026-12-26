package extract

import (
	"strings"
	"unicode/utf8"

	ts "github.com/microsoft/TypeScript/tsc/shim/testscript"
)

// FormatExpression breaks an expression that is longer than width into lines,
// at the items of arrays and objects and at the arguments of calls. It changes
// nothing but the whitespace between them, and returns what it cannot parse
// or break as it is.
func FormatExpression(text string, width int) string {
	if utf8.RuneCountInString(text) <= width {
		return text
	}
	s, _ := ParseExpression(text, width)
	return s
}

// ParseExpression is FormatExpression, but parses text even when it is short,
// and reports whether it is an expression.
func ParseExpression(text string, width int) (string, bool) {
	// The parentheses make {} an object, and the newline ends a // comment.
	f, err := parse("/__testscript_format.ts", "("+text+"\n)")
	if err != nil || len(f.sf.Diagnostics()) > 0 || len(f.sf.Statements.Nodes) != 1 {
		return text, false
	}
	s := f.sf.Statements.Nodes[0]
	if s.Kind != ts.KindExpressionStatement || s.Expression().Kind != ts.KindParenthesizedExpression {
		return text, false
	}
	if utf8.RuneCountInString(text) <= width {
		return text, true
	}
	n := s.Expression().Expression()
	// Leave room for the comma after an item.
	p := formatter{file: f, width: width - 1}
	p.raw(1, f.start(n))
	p.node(n, 0)
	p.raw(n.End(), len(f.text)-len("\n)"))
	return p.out.String(), true
}

type formatter struct {
	*file
	width int
	out   strings.Builder
	col   int
}

func (p *formatter) write(s string) {
	p.out.WriteString(s)
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		p.col = 0
		s = s[i+1:]
	}
	p.col += utf8.RuneCountInString(s)
}

// raw writes the source between two offsets.
func (p *formatter) raw(from, to int) { p.write(p.text[from:to]) }

func (p *formatter) newline(indent int) { p.write("\n" + strings.Repeat("  ", indent)) }

func (p *formatter) node(n *ts.Node, indent int) {
	start, end := p.start(n), n.End()
	if p.col+utf8.RuneCountInString(p.text[start:end]) <= p.width {
		p.raw(start, end)
		return
	}
	switch n.Kind {
	case ts.KindArrayLiteralExpression:
		p.list(start+1, n.Elements(), end, indent)
	case ts.KindObjectLiteralExpression:
		p.list(start+1, n.Properties(), end, indent)
	case ts.KindCallExpression, ts.KindNewExpression:
		callee := n.Expression()
		p.raw(start, p.start(callee))
		p.node(callee, indent)
		args := n.ArgumentList()
		if args == nil || len(args.Nodes) == 0 {
			p.raw(callee.End(), end)
			return
		}
		p.raw(callee.End(), args.Pos()-1)
		if a := args.Nodes[0]; len(args.Nodes) == 1 && (a.Kind == ts.KindArrayLiteralExpression || a.Kind == ts.KindObjectLiteralExpression) {
			// ok({
			//   a: 1
			// })
			p.raw(args.Pos()-1, p.start(a))
			p.node(a, indent)
			p.raw(a.End(), end)
			return
		}
		p.list(args.Pos(), args.Nodes, end, indent)
	case ts.KindPropertyAssignment:
		p.within(n, n.Initializer(), indent)
	case ts.KindPropertyAccessExpression, ts.KindParenthesizedExpression, ts.KindAwaitExpression,
		ts.KindSpreadElement, ts.KindSpreadAssignment, ts.KindAsExpression, ts.KindSatisfiesExpression:
		p.within(n, n.Expression(), indent)
	default:
		p.raw(start, end)
	}
}

// within formats child, the only part of n that may be broken.
func (p *formatter) within(n, child *ts.Node, indent int) {
	p.raw(p.start(n), p.start(child))
	p.node(child, indent)
	p.raw(child.End(), n.End())
}

// list writes the items of a bracketed list, one per line. from is the offset
// after the opening bracket, and end the one after the closing bracket.
func (p *formatter) list(from int, items []*ts.Node, end, indent int) {
	if !p.plain(from, items, end) {
		p.raw(from-1, end)
		return
	}
	p.raw(from-1, from)
	for i, item := range items {
		p.newline(indent + 1)
		p.node(item, indent+1)
		next := end - 1
		if i+1 < len(items) {
			next = p.start(items[i+1])
		}
		p.write(strings.TrimSpace(p.text[item.End():next]))
	}
	p.newline(indent)
	p.raw(end-1, end)
}

// plain reports whether there are items, and nothing but commas between them:
// no comments and no holes.
func (p *formatter) plain(from int, items []*ts.Node, end int) bool {
	if len(items) == 0 {
		return false
	}
	for _, item := range items {
		if item.Kind == ts.KindOmittedExpression || !p.separator(from, p.start(item)) {
			return false
		}
		from = item.End()
	}
	return p.separator(from, end-1)
}

func (p *formatter) separator(from, to int) bool {
	s := strings.TrimSpace(p.text[from:to])
	return s == "" || s == ","
}
