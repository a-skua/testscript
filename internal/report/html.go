package report

import (
	_ "embed"
	"fmt"
	"html"
	"slices"
	"strings"

	"github.com/a-skua/testscript/internal/coverage"
	"github.com/a-skua/testscript/internal/extract"
)

// The page is written by hand rather than with html/template: templates
// call methods through reflection, which makes the Go linker keep every
// exported method of every reachable type and grows the Wasm binary from
// ~13 MB to ~60 MB because of the TypeScript AST.

//go:embed style.css
var styleCSS string

// caseWidth is the length from which the call, the expected and the actual
// value of a case are broken into lines, so that the columns of the table stay
// readable. The cells do not wrap: a wide table scrolls.
const caseWidth = 36

type writer struct{ strings.Builder }

func (w *writer) raw(s ...string) {
	for _, x := range s {
		w.WriteString(x)
	}
}

// text writes escaped text.
func (w *writer) text(s string) { w.WriteString(html.EscapeString(s)) }

// attr writes escaped text for an attribute value.
func (w *writer) attr(s string) string { return html.EscapeString(s) }

func statusLabel(s string) string {
	switch s {
	case pass:
		return "passed"
	case fail:
		return "failed"
	case ignored:
		return "ignored"
	}
	return ""
}

func (w *writer) badge(status string) {
	if status == "" {
		return
	}
	w.raw(`<span class="badge `, status, `">`, statusLabel(status), `</span>`)
}

// counts are the examples of a part of the report, by their status.
type counts struct{ passed, failed int }

func (c *counts) add(bs []blockView) {
	for _, b := range bs {
		switch b.Status {
		case pass:
			c.passed++
		case fail:
			c.failed++
		}
	}
}

// counts counts the examples of the comment.
func (d docView) counts() counts {
	var c counts
	c.add(d.Description)
	for _, tags := range [][]tagView{d.Params, d.Returns, d.Examples, d.Other} {
		for _, t := range tags {
			c.add(t.Blocks)
		}
	}
	return c
}

// counts counts the examples of the file, and the file itself as failed when
// it could not be read or parsed, as the summary does.
func (f fileView) counts() counts {
	var c counts
	if f.Error != "" {
		c.failed++
	}
	if f.Doc != nil {
		d := f.Doc.counts()
		c.passed += d.passed
		c.failed += d.failed
	}
	for _, s := range f.Symbols {
		d := s.Doc.counts()
		c.passed += d.passed
		c.failed += d.failed
	}
	return c
}

// countBadge writes the badge of a status with how many examples have it.
// Something that failed also shows how many passed, if any did.
func (w *writer) countBadge(status string, c counts) {
	switch status {
	case pass:
		w.raw(fmt.Sprintf(`<span class="badge pass">%d passed</span>`, c.passed))
	case fail:
		w.raw(fmt.Sprintf(`<span class="badge fail">%d failed</span>`, c.failed))
		if c.passed > 0 {
			w.raw(fmt.Sprintf(`<span class="badge pass">%d passed</span>`, c.passed))
		}
	default:
		w.badge(status)
	}
}

// blockBadge writes the badge of a code block. That of a test block counts
// its cases; a case that could not be parsed has failed.
func (w *writer) blockBadge(b blockView) {
	if !b.IsTest || len(b.Cases)+len(b.CaseErrors) == 0 {
		w.badge(b.Status)
		return
	}
	c := counts{failed: len(b.CaseErrors)}
	for _, x := range b.Cases {
		if x.Status == pass {
			c.passed++
		} else {
			c.failed++
		}
	}
	switch {
	case b.Status == pass:
		w.countBadge(pass, c)
	case b.Status == fail && c.failed > 0:
		w.countBadge(fail, c)
	default:
		// Ignored, or failed with every case passing, as on a type error.
		w.badge(b.Status)
	}
}

// coverageBadge writes the share of the lines that ran. Its title says
// which did not.
func (w *writer) coverageBadge(c *coverage.Stats) {
	if c == nil {
		return
	}
	title := fmt.Sprintf("%d of %d lines ran", c.Covered, c.Lines)
	if len(c.NotRun) > 0 {
		title += "; not run: " + coverage.Spans(c.NotRun)
	}
	w.raw(`<span class="badge coverage" title="`, w.attr(title), `">`, fmt.Sprintf("%d%% lines", c.Percent()), `</span>`)
}

// notRun writes the lines of a declaration that no example ran.
func (w *writer) notRun(c *coverage.Stats) {
	if c == nil || len(c.NotRun) == 0 {
		return
	}
	w.raw(`<p class="not-run">Not run by the examples: line`)
	if len(c.NotRun) > 1 {
		w.raw("s")
	}
	w.raw(" ", coverage.Spans(c.NotRun), "</p>\n")
}

// changed writes the badge of something the diff changed.
func (w *writer) changed(changed bool) {
	if changed {
		w.raw(`<span class="badge changed">changed</span>`)
	}
}

// classAttr returns a class attribute for classes that start with a space,
// as changedClass returns them.
func classAttr(classes string) string {
	if classes == "" {
		return ""
	}
	return ` class="` + classes[1:] + `"`
}

// filters are the views of the HTML report, each with what it shows: an
// item of the report (a declaration, a module comment or the error of a file)
// is shown when it has the class of the filter. The report has no JavaScript,
// so the filters are radio buttons that its style sheet reads.
var filters = []struct{ class, label string }{
	{fail, "failed"},
	{"changed", "changed"},
	{pass, "passed"},
	{ignored, "ignored"},
}

// shown reports whether the filter of a class has something to show. The
// summary counts blocks, not items: a declaration with an ignored block and a
// passing one has passed, so it does not tell.
func (p pageView) shown(class string) bool {
	for _, f := range p.Files {
		if strings.Contains(f.hasClass()+" ", " has-"+class+" ") {
			return true
		}
	}
	return false
}

// itemClass returns the classes of an item of the report, which the filters
// read, starting with a space.
func itemClass(status string, changed bool) string {
	c := " item"
	if status != "" {
		c += " " + status
	}
	return c + changedClass(changed)
}

// hasClass returns the classes of a file that say what the filters show of
// it, starting with a space.
func (f fileView) hasClass() string {
	has := map[string]bool{}
	add := func(status string, changed bool) {
		has[status] = true
		has["changed"] = has["changed"] || changed
	}
	if f.Error != "" {
		add(fail, false)
	}
	if f.Doc != nil {
		add(f.DocStatus, f.Doc.Changed)
	}
	for _, s := range f.Symbols {
		add(s.Status, s.Changed)
	}
	c := ""
	for _, x := range filters {
		if has[x.class] {
			c += " has-" + x.class
		}
	}
	return c
}

// changedClass returns the class of something the diff changed.
func changedClass(changed bool) string {
	if changed {
		return " changed"
	}
	return ""
}

func writePage(p pageView) string {
	w := &writer{}
	w.raw("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n",
		"<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n<title>")
	w.text(p.Meta.Title)
	w.raw("</title>\n<style>\n", styleCSS, "</style>\n</head>\n<body>\n")
	w.raw("<div class=\"layout\">\n")

	// Navigation.
	w.raw("<nav>\n<h1>")
	w.text(p.Meta.Title)
	w.raw("</h1>\n<div class=\"gen\">")
	w.text(p.Meta.GeneratedAt)
	w.raw("</div>\n<ul>\n")
	for _, f := range p.Files {
		w.raw(`<li class="file`, changedClass(f.Changed), f.hasClass(), `"><a href="#`, w.attr(f.Anchor), `">`)
		w.text(f.Path)
		w.raw("</a></li>\n")
		if f.UsageAnchor != "" {
			w.navItem(usageTitle, f.UsageAnchor, f.DocStatus, f.Doc.Changed, f.Doc.Examples)
		} else if f.Doc != nil && titled(f.Doc.Examples) {
			// The module comment has no title to list its examples under.
			w.raw(`<li class="sym`, itemClass(f.DocStatus, f.Doc.Changed), `">`)
			w.navExamples(f.Doc.Examples)
			w.raw("</li>\n")
		}
		if slices.ContainsFunc(f.Headings, func(h headingView) bool { return h.HTML != "" }) {
			w.raw(`<li class="sym`, itemClass(f.DocStatus, f.Doc.Changed), `">`, "\n<ul class=\"examples\">\n")
			for _, h := range f.Headings {
				if h.HTML == "" {
					continue
				}
				w.navExample(" h"+itoa(h.Level)+changedClass(h.Changed), h.Status, h.Anchor, h.HTML)
			}
			w.raw("</ul></li>\n")
		}
		for _, s := range f.Symbols {
			w.navItem(s.Name, s.Anchor, s.Status, s.Changed, s.Doc.Examples)
		}
	}
	w.raw("</ul>\n</nav>\n<main>\n")

	// Summary.
	w.raw("<div class=\"summary\">\n")
	switch p.Status {
	case fail:
		w.raw(`<span class="verdict fail">✕ Failed</span>`)
	case pass:
		w.raw(`<span class="verdict pass">✓ Passed</span>`)
	default:
		w.raw(`<span class="verdict">No examples ran</span>`)
	}
	w.raw(fmt.Sprintf(`<span class="badge pass">%d passed</span><span class="badge fail">%d failed</span>`, p.Summary.Passed, p.Summary.Failed))
	if p.Summary.Ignored > 0 {
		w.raw(fmt.Sprintf(`<span class="badge ignored">%d ignored</span>`, p.Summary.Ignored))
	}
	if p.Summary.CasesPassed+p.Summary.CasesFailed > 0 {
		w.raw(fmt.Sprintf(`<span class="badge kind">test cases: %d passed, %d failed</span>`, p.Summary.CasesPassed, p.Summary.CasesFailed))
	}
	if p.Diff {
		w.raw(fmt.Sprintf(`<span class="badge changed">%d changed</span>`, p.Changed))
	}
	if c := p.Coverage; c != nil {
		if c.Lines == 0 {
			w.raw(`<span class="badge coverage">coverage: no file ran</span>`)
		} else {
			w.raw(fmt.Sprintf(`<span class="badge coverage">coverage: %d%% of lines (%d/%d)</span>`, c.Percent(), c.Covered, c.Lines))
		}
	}
	w.raw(`<div class="meta">`)
	w.text(fmt.Sprintf("%d file(s)", len(p.Files)))
	if p.Meta.Runtime != "" {
		w.text(" · " + p.Meta.Runtime)
	}
	if p.Meta.Root != "" {
		w.text(" · " + p.Meta.Root)
	}
	w.raw("</div>\n")
	// Each radio button is next to its label, so that the focus scrolls the
	// label into view.
	w.raw(`<div class="filters"><span>Show</span>`,
		`<input type="radio" name="filter" id="filter-all" class="filter" checked><label for="filter-all">all</label>`)
	for _, f := range filters {
		if p.shown(f.class) {
			w.raw(`<input type="radio" name="filter" id="filter-`, f.class, `" class="filter"><label for="filter-`, f.class, `">`, f.label, `</label>`)
		}
	}
	w.raw("</div>\n</div>\n")

	for _, f := range p.Files {
		w.file(f)
	}
	w.raw("</main>\n</div>\n</body>\n</html>\n")
	return w.String()
}

// usageTitle is the title of a module comment with test blocks.
const usageTitle = "Module usage"

// navItem writes the link to an item of a file, and to its examples.
func (w *writer) navItem(name, anchor, status string, changed bool, examples []tagView) {
	w.raw(`<li class="sym`, itemClass(status, changed), `">`)
	w.dot(status)
	w.raw(`<a href="#`, w.attr(anchor), `">`)
	w.text(name)
	w.linkStatus(status)
	w.raw("</a>")
	w.navExamples(examples)
	w.raw("</li>\n")
}

func (w *writer) dot(status string) {
	w.raw(`<span class="dot `, status, `" title="`, statusLabel(status), `"></span>`)
}

// titled reports whether one of the examples has a title.
func titled(examples []tagView) bool {
	return slices.ContainsFunc(examples, func(t tagView) bool { return t.Anchor != "" })
}

// navExamples writes the links to the examples with a title, so that the
// navigation shows what is tested. They are not items: the filters show them
// with what they belong to, as they do in the report.
func (w *writer) navExamples(examples []tagView) {
	if !titled(examples) {
		return
	}
	w.raw("\n<ul class=\"examples\">\n")
	for _, t := range examples {
		if t.Anchor == "" {
			continue
		}
		w.navExample(changedClass(t.Changed || anyChanged(t.Blocks)), t.status(), t.Anchor, linkText(t.HeadHTML))
	}
	w.raw("</ul>")
}

// navExample writes the link to an example, or to a heading of a Markdown
// file. classes start with a space, as for classAttr.
func (w *writer) navExample(classes, status, anchor, titleHTML string) {
	w.raw("<li", classAttr(classes), ">")
	w.dot(status)
	w.raw(`<a href="#`, w.attr(anchor), `">`, titleHTML)
	w.linkStatus(status)
	w.raw("</a></li>\n")
}

// linkStatus writes the status as text in a link of the index, for screen
// readers: the dot shows it only by its color.
func (w *writer) linkStatus(status string) {
	if status != "" {
		w.raw(`<span class="sr-only">, `, statusLabel(status), "</span>")
	}
}

// linkText makes rendered markdown the text of a link: it keeps only the tags
// that style text, as a link cannot have links or blocks in it. An image
// becomes its alternative text.
func linkText(h string) string {
	var b strings.Builder
	for {
		text, rest, ok := strings.Cut(h, "<")
		b.WriteString(text)
		if !ok {
			return strings.TrimSpace(b.String())
		}
		tag, after, _ := strings.Cut(rest, ">")
		switch strings.TrimPrefix(tag, "/") {
		case "code", "em", "strong", "del":
			b.WriteString("<" + tag + ">")
		default:
			if strings.HasPrefix(tag, "img ") {
				_, alt, _ := strings.Cut(tag, ` alt="`)
				alt, _, _ = strings.Cut(alt, `"`)
				b.WriteString(alt)
			}
		}
		h = after
	}
}

func (w *writer) file(f fileView) {
	w.raw(`<section class="file`, f.hasClass(), `" id="`, w.attr(f.Anchor), `">`, "\n<h2>")
	w.text(f.Path)
	w.raw(" ")
	w.countBadge(f.Status, f.counts())
	w.coverageBadge(f.Coverage)
	w.changed(f.Changed)
	w.raw("</h2>\n")
	if f.Error != "" {
		w.raw(`<div class="error-box item fail">`)
		w.text(f.Error)
		w.raw("</div>\n")
	}
	if f.Doc != nil {
		w.raw(`<div class="doc module`, itemClass(f.DocStatus, f.Doc.Changed), `"`)
		if f.UsageAnchor != "" {
			w.raw(` id="`, w.attr(f.UsageAnchor), `">`, "\n<h3>", usageTitle, " ")
			w.countBadge(f.DocStatus, f.Doc.counts())
			w.changed(f.Doc.Changed)
			w.raw("</h3>\n")
		} else {
			w.raw(">")
		}
		w.doc(*f.Doc)
		w.raw("</div>\n")
	}
	if len(f.Symbols) == 0 && f.Doc == nil && f.Error == "" {
		w.raw(`<p class="empty">No documented declarations.</p>`)
	}
	for _, s := range f.Symbols {
		w.raw(`<article class="symbol`, itemClass(s.Status, s.Changed), `" id="`, w.attr(s.Anchor), `">`, "\n<h3>")
		w.raw(`<span class="name">`)
		w.text(s.Name)
		w.raw(`</span> <span class="badge kind">`)
		if !s.Exported {
			w.raw("internal ")
		}
		w.text(s.Kind)
		w.raw("</span> ")
		w.countBadge(s.Status, s.Doc.counts())
		w.coverageBadge(s.Coverage)
		w.changed(s.Changed)
		w.raw(fmt.Sprintf(`<span class="line">line %d</span></h3>`, s.Line), "\n")
		w.raw(`<pre class="signature"><code>`)
		w.code(s.Signature, "ts")
		w.raw("</code></pre>\n")
		w.notRun(s.Coverage)
		w.raw("<div class=\"doc\">")
		w.doc(s.Doc)
		w.raw("</div>\n</article>\n")
	}
	w.raw("</section>\n")
}

func (w *writer) doc(d docView) {
	w.blocks(d.Description)
	if len(d.Params) > 0 {
		w.raw("<h4>Parameters</h4>\n<dl class=\"params\">\n")
		for _, t := range d.Params {
			w.raw("<dt", classAttr(changedClass(t.Changed)), ">")
			w.text(t.Param)
			w.raw("</dt><dd>")
			w.raw(t.HeadHTML)
			w.blocks(t.Blocks)
			w.raw("</dd>\n")
		}
		w.raw("</dl>\n")
	}
	for _, t := range d.Returns {
		w.tag(t)
	}
	if len(d.Examples) > 0 {
		w.raw("<h4>Examples</h4>\n")
		for _, t := range d.Examples {
			if t.Head != "" {
				w.raw(`<div class="example-title`, changedClass(t.Changed), `" id="`, w.attr(t.Anchor), `">`)
				w.raw(t.HeadHTML)
				w.raw("</div>\n")
			}
			w.blocks(t.Blocks)
		}
	}
	for _, t := range d.Other {
		w.tag(t)
	}
}

func (w *writer) tag(t tagView) {
	w.raw("<h4>")
	w.text(t.Name)
	w.raw("</h4>\n<div>")
	if t.Head != "" {
		if t.Changed {
			w.raw(`<div class="text changed">`, t.HeadHTML, "</div>")
		} else {
			w.raw(t.HeadHTML)
		}
	}
	w.blocks(t.Blocks)
	w.raw("</div>\n")
}

func (w *writer) blocks(bs []blockView) {
	for _, b := range bs {
		w.block(b)
	}
}

func (w *writer) block(b blockView) {
	if !b.IsCode {
		if b.Changed {
			w.raw(`<div class="text changed">`, b.HTML, "</div>\n")
		} else {
			w.raw(b.HTML)
		}
		return
	}
	info := b.Info
	if info == "" {
		info = "code"
	}
	w.raw(`<div class="code `, b.Status, changedClass(b.Changed), `">`, "\n", `<div class="head"><span class="lang">`)
	w.text(info)
	w.raw("</span> ")
	w.blockBadge(b)
	w.changed(b.Changed)
	w.raw(fmt.Sprintf(`<span class="time">line %d`, b.Line))
	if b.DurationMs > 0 {
		w.raw(fmt.Sprintf(" · %.0f ms", b.DurationMs))
	}
	w.raw("</span></div>\n")

	if b.IsTest && len(b.Cases) > 0 {
		w.raw("<table class=\"cases\">\n<thead><tr><th></th><th>call</th><th>expected</th><th>actual</th></tr></thead>\n<tbody>\n")
		for _, c := range b.Cases {
			mark := "✕"
			if c.Status == pass {
				mark = "✓"
			}
			w.raw(`<tr class="`, c.Status, changedClass(c.Changed), `"><td class="status"><span class="badge `, c.Status, `">`, mark, "</span></td>")
			w.expression(c.Call)
			w.expression(c.Expected)
			w.raw("<td>")
			if v, ok := actualValue(c.Actual); ok {
				w.actual(v, false)
			} else {
				w.actual(c.Actual, c.Expected == throws)
			}
			if c.Error != "" {
				w.raw(`<div class="err">`)
				w.text(c.Error)
				w.raw("</div>")
			}
			w.raw("</td></tr>\n")
		}
		w.raw("</tbody>\n</table>\n")
	} else {
		if b.ChangedLines != nil {
			// A gutter marks the changed lines; the code beside it scrolls.
			w.raw(`<div class="lines"><pre class="gutter" aria-hidden="true">`)
			for i, c := range b.ChangedLines {
				if i > 0 {
					w.raw("\n")
				}
				if c {
					w.raw(`<span class="add">+</span>`)
				} else {
					w.raw(" ")
				}
			}
			w.raw("</pre>")
		}
		w.raw("<pre><code>")
		if isScript(b.Lang) {
			lang := b.Lang
			if b.IsTest {
				lang = "ts"
			}
			w.code(b.Code, lang)
		} else {
			w.text(b.Code)
		}
		w.raw("</code></pre>\n")
		if b.ChangedLines != nil {
			w.raw("</div>\n")
		}
	}
	for _, e := range b.CaseErrors {
		w.raw(`<div class="case-errors">`)
		w.text(fmt.Sprintf("line %d: %s: %s", b.Line+e.Line, e.Message, e.Source))
		w.raw("</div>\n")
	}
	if b.Error != "" {
		w.raw(`<div class="case-errors">`)
		w.text(b.Error)
		w.raw("</div>\n")
	}
	w.output("stdout", b.Stdout)
	w.output("stderr", b.Stderr)
	w.raw("</div>\n")
}

// expression writes a table cell with an expression, broken into lines when it
// is long.
func (w *writer) expression(source string) {
	w.raw("<td>")
	w.expected(extract.FormatExpression(source, caseWidth))
	w.raw("</td>")
}

// actualValue breaks an actual value into lines the way expression breaks
// expected ones, so that the lines of the two line up, rather than where the
// runtime broke them. It reports false for what is not an expression, such as
// Map(1) { "a" => 1 } or an error with its stack trace, and for what may have
// text of the value outside strings, as Symbol(a b) has: those are shown as
// the runtime printed them.
func actualValue(s string) (string, bool) {
	if strings.HasPrefix(s, throws+" ") || strings.Contains(s, "\n    at ") {
		return s, false
	}
	flat, ok := flatten(s)
	if !ok {
		return s, false
	}
	v, ok := extract.ParseExpression(flat, caseWidth)
	if !ok {
		return s, false
	}
	return v, true
}

// flatten puts a value on one line. It changes only the whitespace between
// tokens: a line break and the indentation around it become a space. It
// reports false when the value has a symbol.
func flatten(s string) (string, bool) {
	var b strings.Builder
	ok := true
	// A gap is the text between two tokens, so it has no strings in it.
	gap := func(g string) {
		ok = ok && !strings.Contains(g, "Symbol(")
		lines := strings.Split(g, "\n")
		for i := range lines {
			if i > 0 {
				lines[i] = strings.TrimLeft(lines[i], " \t\r")
			}
			if i+1 < len(lines) {
				lines[i] = strings.TrimRight(lines[i], " \t\r")
			}
		}
		b.WriteString(strings.Join(lines, " "))
	}
	pos := 0
	for _, t := range extract.Tokens(s, "ts") {
		gap(s[pos:t.Start])
		b.WriteString(s[t.Start:t.End])
		pos = t.End
	}
	gap(s[pos:])
	return b.String(), ok
}

func (w *writer) output(label, s string) {
	if s == "" {
		return
	}
	w.raw(`<div class="out `, label, `"><div class="label">`, label, "</div><pre>")
	w.text(s)
	w.raw("</pre></div>\n")
}

// splitParam splits "name - description" (or "{type} name description").
func splitParam(head string) (string, string) {
	head = strings.TrimSpace(head)
	if strings.HasPrefix(head, "{") {
		if i := strings.IndexByte(head, '}'); i >= 0 {
			head = strings.TrimSpace(head[i+1:])
		}
	}
	name, desc, _ := strings.Cut(head, " ")
	desc = strings.TrimSpace(desc)
	desc = strings.TrimSpace(strings.TrimPrefix(desc, "-"))
	return name, desc
}

// inlineHTML removes the <p> around rendered markdown of one paragraph.
func inlineHTML(h string) string {
	h = strings.TrimSpace(h)
	if strings.HasPrefix(h, "<p>") && strings.HasSuffix(h, "</p>") && strings.Count(h, "<p>") == 1 {
		return h[3 : len(h)-4]
	}
	return h
}
