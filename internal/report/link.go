package report

import (
	"html"
	"strings"

	gast "github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	gmrenderer "github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Inline {@link} tags of JSDoc:
//
//	{@link parse}               the name, linked
//	{@linkcode parse}           the name as code, linked
//	{@linkplain parse}          the same as {@link parse}
//	{@link parse | the parser}  other text, also written {@link parse the parser}
//	{@link https://example.com} a URL
//
// A name links to the declaration of that name in the report, one in the same
// file first. A member that is not documented links to its owner, so that
// Options.check links to Options. A name the report does not have is written
// without a link. A tag must be on one line; it is not a tag inside code
// spans.

var kindJSDocLink = gast.NewNodeKind("JSDocLink")

type jsdocLink struct {
	gast.BaseInline
	Label string
	Href  string
	Code  bool
}

func (n *jsdocLink) Kind() gast.NodeKind { return kindJSDocLink }

func (n *jsdocLink) Dump(src []byte, level int) {
	gast.DumpHelper(n, src, level, map[string]string{"Label": n.Label, "Href": n.Href}, nil)
}

// resolverKey holds the resolver of the text being rendered in the parser
// context.
var resolverKey = parser.NewContextKey()

// resolver returns the href of a name, or false.
type resolver func(name string) (string, bool)

type linkParser struct{}

func (linkParser) Trigger() []byte { return []byte{'{'} }

func (linkParser) Parse(_ gast.Node, block text.Reader, pc parser.Context) gast.Node {
	line, _ := block.PeekLine()
	s := string(line)
	var code bool
	var rest string
	switch {
	case strings.HasPrefix(s, "{@linkcode"):
		code, rest = true, s[len("{@linkcode"):]
	case strings.HasPrefix(s, "{@linkplain"):
		rest = s[len("{@linkplain"):]
	case strings.HasPrefix(s, "{@link"):
		rest = s[len("{@link"):]
	default:
		return nil
	}
	end := strings.IndexByte(rest, '}')
	if end < 0 || rest == "" || (rest[0] != ' ' && rest[0] != '\t') {
		return nil
	}
	target, label := splitLink(rest[:end])
	if target == "" {
		return nil
	}
	block.Advance(len(s) - len(rest) + end + 1)

	n := &jsdocLink{Label: label, Code: code}
	if n.Label == "" {
		n.Label = target
	}
	if isURL(target) {
		n.Href = target
	} else if r, ok := pc.Get(resolverKey).(resolver); ok {
		n.Href, _ = r(target)
	}
	return n
}

// splitLink splits the inside of a tag into its target and its text.
func splitLink(s string) (string, string) {
	s = strings.TrimSpace(s)
	if target, label, ok := strings.Cut(s, "|"); ok {
		return strings.TrimSpace(target), strings.TrimSpace(label)
	}
	target, label, _ := strings.Cut(s, " ")
	return target, strings.TrimSpace(label)
}

func isURL(s string) bool {
	return strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://")
}

type linkRenderer struct{}

func (linkRenderer) RegisterFuncs(reg gmrenderer.NodeRendererFuncRegisterer) {
	reg.Register(kindJSDocLink, func(w util.BufWriter, _ []byte, node gast.Node, entering bool) (gast.WalkStatus, error) {
		if !entering {
			return gast.WalkContinue, nil
		}
		n := node.(*jsdocLink)
		if n.Href != "" {
			_, _ = w.WriteString(`<a href="` + html.EscapeString(n.Href) + `">`)
		}
		if n.Code {
			_, _ = w.WriteString("<code>")
		}
		_, _ = w.WriteString(html.EscapeString(n.Label))
		if n.Code {
			_, _ = w.WriteString("</code>")
		}
		if n.Href != "" {
			_, _ = w.WriteString("</a>")
		}
		return gast.WalkSkipChildren, nil
	})
}

// links finds the anchors of the declarations in the report.
type links struct {
	// anchors maps a name to its declarations, in the order of the files.
	anchors map[string][]linkTarget
}

type linkTarget struct {
	file   int
	anchor string
}

func (l *links) add(name string, file int, anchor string) {
	if l.anchors == nil {
		l.anchors = map[string][]linkTarget{}
	}
	l.anchors[name] = append(l.anchors[name], linkTarget{file, anchor})
}

// resolve returns the href of name for the text of the given file.
func (l *links) resolve(file int) resolver {
	return func(name string) (string, bool) {
		name = strings.TrimSuffix(name, "()")
		for name != "" {
			if a, ok := l.find([]string{name, swapMember(name)}, file); ok {
				return "#" + a, true
			}
			// A member that is not documented: try its owner.
			i := strings.LastIndexAny(name, ".#")
			if i < 0 {
				break
			}
			name = name[:i]
		}
		return "", false
	}
}

// find returns the anchor of a declaration with one of the names: one in the
// given file first, otherwise the one in the first file that has any.
func (l *links) find(names []string, file int) (string, bool) {
	for _, n := range names {
		for _, t := range l.anchors[n] {
			if t.file == file {
				return t.anchor, true
			}
		}
	}
	var first *linkTarget
	for _, n := range names {
		// The targets of a name are in the order of the files.
		if ts := l.anchors[n]; len(ts) > 0 && (first == nil || ts[0].file < first.file) {
			first = &ts[0]
		}
	}
	if first == nil {
		return "", false
	}
	return first.anchor, true
}

// swapMember turns Point.norm into Point#norm and back, since JSDoc writes
// both for instance members.
func swapMember(name string) string {
	i := strings.LastIndexAny(name, ".#")
	if i < 0 {
		return name
	}
	sep := "#"
	if name[i] == '#' {
		sep = "."
	}
	return name[:i] + sep + name[i+1:]
}
