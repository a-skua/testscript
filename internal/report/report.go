// Package report renders a plan and the results of its jobs as a single
// self-contained HTML document (the API documentation with every example's
// outcome and output inline) or as JSON (the outcomes only).
package report

import (
	"bytes"
	"fmt"
	"html"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	gmrenderer "github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"github.com/a-skua/testscript/internal/coverage"
	"github.com/a-skua/testscript/internal/diff"
	"github.com/a-skua/testscript/internal/plan"
	"github.com/a-skua/testscript/internal/testblock"
)

// Result is the outcome of running one job.
type Result struct {
	ID         string  `json:"id"`
	Code       int     `json:"code"`
	Stdout     string  `json:"stdout"`
	Stderr     string  `json:"stderr"`
	DurationMs float64 `json:"durationMs"`
}

// Meta describes the run.
type Meta struct {
	Title string `json:"title"`
	// TestscriptVersion is the version of testscript that made the report,
	// kept apart from Title so that a title of one's own does not hide it.
	TestscriptVersion string `json:"testscriptVersion"`
	Root              string `json:"root"`
	GeneratedAt       string `json:"generatedAt"`
	Runtime           string `json:"runtime"`
}

// Summary counts outcomes. Passed and Failed count tests: a ts or js block is
// one test, and each line of a test block is one (see blockView.tally).
type Summary struct {
	Passed  int `json:"passed"`
	Failed  int `json:"failed"`
	Ignored int `json:"ignored"`
	// Cases counts the lines of test blocks whose block ran, by their own
	// result, and those that could not be parsed. A line with no result, as
	// when its block crashed, has failed.
	CasesPassed int `json:"casesPassed"`
	CasesFailed int `json:"casesFailed"`
}

// Failure locates one failing block, for terminal output.
type Failure struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Symbol  string `json:"symbol"`
	Message string `json:"message"`
}

// Formats of the report.
const (
	FormatHTML = "html"
	FormatJSON = "json"
)

// Options selects what Render produces.
type Options struct {
	// Format is FormatHTML (the default) or FormatJSON.
	Format string `json:"format"`
	// Diff is a unified diff. The report marks what it changes.
	Diff string `json:"diff,omitempty"`
	// Coverage is what the examples ran of the documented files. The report
	// shows the share of lines that ran when it is set.
	Coverage *coverage.Input `json:"coverage,omitempty"`
}

// Output is what Render returns.
type Output struct {
	// Content is the report in the requested format.
	Content  string    `json:"content"`
	Summary  Summary   `json:"summary"`
	Failures []Failure `json:"failures"`
	// Coverage counts the lines of the documented files that the examples
	// ran, nil when coverage was not measured.
	Coverage *coverage.Stats `json:"coverage,omitempty"`
}

// Status of a block or symbol.
const (
	none    = ""
	pass    = "pass"
	fail    = "fail"
	ignored = "ignored"
)

type caseView struct {
	Line     int
	Call     string
	Expected string
	Actual   string
	Error    string
	Status   string
	Changed  bool
}

type blockView struct {
	HTML       string // rendered markdown
	IsCode     bool
	Lang       string
	Info       string
	Code       string
	Line       int
	Status     string
	IsTest     bool
	Cases      []caseView
	CaseErrors []testblock.Error
	Error      string
	Stdout     string
	Stderr     string
	DurationMs float64
	// Changed is set when the diff changes the block. ChangedLines are
	// the lines of Code it adds or changes.
	Changed      bool
	ChangedLines []bool
	// tally counts the tests of the block, as its badge and the summary do.
	tally counts
	// blockFailure is set when a test block failed although every case
	// passed, as on a type error. It is one failed test.
	blockFailure bool
}

type tagView struct {
	Name string
	Head string
	// HeadHTML is Head rendered: for a parameter only its description, and
	// without the surrounding <p> for a parameter and an example.
	HeadHTML string
	// Param is the name of a parameter.
	Param  string
	Blocks []blockView
	// Changed is set when the diff changes the tag's line, with its Head.
	Changed bool
	// Anchor is the anchor of an example with a title. Empty otherwise.
	Anchor string
}

// status returns the status of the tag's blocks.
func (t tagView) status() string {
	status := none
	for _, b := range t.Blocks {
		status = merge(status, b.Status)
	}
	return status
}

type docView struct {
	Description []blockView
	Params      []tagView
	Returns     []tagView
	Examples    []tagView
	Other       []tagView
	// Changed is set when the diff changes a block or a tag's line of the
	// comment, even one that is not shown.
	Changed bool
}

// tested reports whether the comment has a test block that is not ignored.
func (d docView) tested() bool {
	tested := func(bs []blockView) bool {
		return slices.ContainsFunc(bs, func(b blockView) bool { return b.IsTest && (b.Status == pass || b.Status == fail) })
	}
	for _, tags := range [][]tagView{d.Params, d.Returns, d.Examples, d.Other} {
		if slices.ContainsFunc(tags, func(t tagView) bool { return tested(t.Blocks) }) {
			return true
		}
	}
	return tested(d.Description)
}

// anchorExamples gives the examples with a title an anchor. owner is the
// anchor of what the comment documents.
func (d docView) anchorExamples(owner string) {
	for i := range d.Examples {
		if d.Examples[i].Head != "" {
			d.Examples[i].Anchor = "ex-" + owner + "-" + itoa(i)
		}
	}
}

type symbolView struct {
	Anchor    string
	Name      string
	Kind      string
	Exported  bool
	Signature string
	Line      int
	Status    string
	Changed   bool
	Doc       docView
	// Coverage counts the lines of the declaration, nil when it has none or
	// coverage was not measured.
	Coverage *coverage.Stats
}

type fileView struct {
	Anchor string
	Path   string
	// Markdown is set when Doc is a whole Markdown file.
	Markdown bool
	Error    string
	Doc      *docView
	// DocStatus is the status of the examples of the module comment.
	DocStatus string
	// UsageAnchor is the anchor of the module comment when it has test
	// blocks that ran: it is then titled "Module usage". Empty otherwise.
	UsageAnchor string
	Status      string
	Changed     bool
	Symbols     []symbolView
	// Headings are the headings of a Markdown file that the index lists.
	Headings []headingView
	// Coverage counts the lines of the file, nil when no example loaded it
	// or coverage was not measured.
	Coverage *coverage.Stats
}

// headingView is a heading of level 1 or 2 with its section, which ends at the
// next heading of the same level or a higher one.
type headingView struct {
	Level  int
	Anchor string
	// HTML is the title. The index leaves out a heading without one, but its
	// section is still one of its own.
	HTML string
	// Line is the line of the heading in the file.
	Line int
	// Status is the status of the examples in the section.
	Status string
	// Changed is set when the diff changes the section.
	Changed bool
}

type pageView struct {
	Meta    Meta
	Summary Summary
	Files   []fileView
	Status  string
	// Diff is set when the report marks the changes of a diff.
	Diff bool
	// Changed counts the changed declarations and module comments.
	Changed int
	// Coverage sums that of the files, nil when coverage was not measured.
	Coverage *coverage.Stats
}

var md = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithParserOptions(parser.WithInlineParsers(util.Prioritized(linkParser{}, 100))),
	goldmark.WithRendererOptions(gmrenderer.WithNodeRenderers(
		util.Prioritized(escapeRawHTML{}, 0),
		util.Prioritized(linkRenderer{}, 0),
	)),
)

// markdown renders markdown text; raw HTML in it is not passed through.
// {@link} tags link where resolve says, or nowhere when it is nil.
// refs are link reference definitions from outside s.
// Each of prepare may change the parsed text before it is rendered.
func markdown(s string, resolve resolver, refs []parser.Reference, prepare ...func(ast.Node)) string {
	var buf bytes.Buffer
	pc := parser.NewContext()
	for _, ref := range refs {
		pc.AddReference(ref)
	}
	if resolve != nil {
		pc.Set(resolverKey, resolve)
	}
	doc := md.Parser().Parse(text.NewReader([]byte(s)), parser.WithContext(pc))
	for _, f := range prepare {
		f(doc)
	}
	if err := md.Renderer().Render(&buf, []byte(s), doc); err != nil {
		return "<p>" + html.EscapeString(s) + "</p>"
	}
	return buf.String()
}

// markdown renders text of the file being rendered.
func (r *renderer) markdown(s string) string {
	return markdown(s, r.links.resolve(r.fileIndex), r.refs)
}

// markdownText renders a text block of the Markdown file being rendered, and
// adds its headings to those of the file.
func (r *renderer) markdownText(b plan.Block) string {
	s := b.Text
	return markdown(s, r.links.resolve(r.fileIndex), r.refs, func(doc ast.Node) {
		for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
			h, ok := n.(*ast.Heading)
			if !ok || h.Level > 2 || h.Lines().Len() == 0 {
				continue
			}
			line := strings.Count(s[:h.Lines().At(0).Start], "\n")
			if !slices.Contains(b.Headings, line) {
				continue
			}
			var buf bytes.Buffer
			if err := md.Renderer().Render(&buf, []byte(s), h); err != nil {
				continue
			}
			id := "h-" + itoa(r.fileIndex) + "-" + itoa(len(r.headings))
			h.SetAttributeString("id", []byte(id))
			r.headings = append(r.headings, headingView{
				Level:  h.Level,
				Anchor: id,
				HTML:   linkText(buf.String()),
				Line:   b.SourceLine + line,
			})
		}
	})
}

// sections returns the headings of the Markdown file being rendered, with what
// is in their sections.
func (r *renderer) sections(blocks []blockView) []headingView {
	for i := range r.headings {
		h := &r.headings[i]
		end := math.MaxInt
		for _, next := range r.headings[i+1:] {
			if next.Level <= h.Level {
				end = next.Line - 1
				break
			}
		}
		for _, b := range blocks {
			if b.IsCode && h.Line <= b.Line && b.Line <= end {
				h.Status = merge(h.Status, b.Status)
			}
		}
		// Lines removed right before the next heading were in this section,
		// unless they are the old version of that heading.
		h.Changed = r.lines.Touches(h.Line, end) ||
			end < math.MaxInt && !r.lines.Has(end+1) && r.lines.Touches(end, end+1)
	}
	return r.headings
}

// references returns the link reference definitions in a Markdown file, such
// as "[jsr]: https://jsr.io". The text between two code blocks is rendered on
// its own, but may use a definition from anywhere in the file.
func references(d plan.Doc) []parser.Reference {
	pc := parser.NewContext()
	for _, b := range d.Description {
		if b.Kind == "text" {
			md.Parser().Parse(text.NewReader([]byte(b.Text)), parser.WithContext(pc))
		}
	}
	return pc.References()
}

type renderer struct {
	results map[string]Result
	summary Summary
	fails   []Failure
	root    string
	// changes are the changes to each file, nil without a diff.
	changes map[string]*diff.Lines
	// lines are the changes to the file being rendered.
	lines *diff.Lines
	// links are the declarations {@link} tags link to.
	links links
	// fileIndex is the index of the file being rendered.
	fileIndex int
	// refs are the link reference definitions of the file being rendered,
	// when it is Markdown.
	refs []parser.Reference
	// headings are the headings found so far in the file being rendered, when
	// it is Markdown.
	headings []headingView
	// coverage has the lines of each file by path, nil when coverage was not
	// measured.
	coverage map[string]coverage.Lines
}

// Render renders the report.
func Render(p *plan.Plan, results []Result, meta Meta, opts Options) (*Output, error) {
	r := &renderer{results: map[string]Result{}, root: meta.Root, fails: []Failure{}}
	for _, res := range results {
		r.results[res.ID] = res
	}
	page := pageView{Meta: meta, Diff: opts.Diff != ""}
	if page.Diff {
		paths := make([]string, len(p.Files))
		for i, f := range p.Files {
			paths[i] = f.Path
		}
		r.changes = diff.Match(diff.Parse(opts.Diff), paths)
	}
	if opts.Coverage != nil {
		files, err := coverage.Files(*opts.Coverage)
		if err != nil {
			return nil, err
		}
		r.coverage = files
		page.Coverage = &coverage.Stats{}
	}
	for i, f := range p.Files {
		for j, s := range f.Symbols {
			r.links.add(s.Name, i, symbolAnchor(i, j, s.Name))
		}
	}
	for i, f := range p.Files {
		fv := r.file(i, f)
		if page.Coverage != nil && fv.Coverage != nil {
			*page.Coverage = page.Coverage.Add(*fv.Coverage)
		}
		if fv.Doc != nil && fv.Doc.Changed {
			page.Changed++
		}
		for _, s := range fv.Symbols {
			if s.Changed {
				page.Changed++
			}
		}
		page.Files = append(page.Files, fv)
	}
	page.Summary = r.summary
	switch {
	case r.summary.Failed > 0:
		page.Status = fail
	case r.summary.Passed > 0:
		page.Status = pass
	}
	out := &Output{Summary: r.summary, Failures: r.fails, Coverage: page.Coverage}
	switch opts.Format {
	case "", FormatHTML:
		out.Content = writePage(page)
	case FormatJSON:
		s, err := writeJSON(page, r.fails)
		if err != nil {
			return nil, err
		}
		out.Content = s
	default:
		return nil, fmt.Errorf("unknown format %q", opts.Format)
	}
	return out, nil
}

func (r *renderer) rel(p string) string {
	if r.root != "" {
		root := strings.TrimSuffix(r.root, "/") + "/"
		if strings.HasPrefix(p, root) {
			return p[len(root):]
		}
	}
	return p
}

func (r *renderer) file(i int, f plan.File) fileView {
	r.lines = r.changes[f.Path]
	r.fileIndex = i
	r.refs = nil
	r.headings = nil
	fv := fileView{Anchor: anchor("file", i, path.Base(f.Path)), Path: r.rel(f.Path), Markdown: f.Markdown, Error: f.Error, Changed: r.lines != nil}
	lines := r.coverage[f.Path]
	if !f.Markdown {
		fv.Coverage = stats(lines, 1, 0)
	}
	ctx := failCtx{file: fv.Path}
	if f.Error != "" {
		r.summary.Failed++
		r.fails = append(r.fails, Failure{File: fv.Path, Message: f.Error})
		fv.Status = fail
	}
	if f.Doc != nil {
		ctx.symbol = docSymbol(f.Markdown)
		if f.Markdown {
			r.refs = references(*f.Doc)
		}
		d, st := r.doc(*f.Doc, ctx)
		fv.Doc = &d
		fv.DocStatus = st
		if f.Markdown {
			fv.Headings = r.sections(d.Description)
			// Such as a blank line, which is in no block.
			d.Changed = d.Changed || slices.ContainsFunc(fv.Headings, func(h headingView) bool { return h.Changed })
		}
		mod := anchor("mod", i, path.Base(f.Path))
		d.anchorExamples(mod)
		if !f.Markdown && d.tested() {
			fv.UsageAnchor = mod
		}
		fv.Status = merge(fv.Status, st)
	}
	for j, s := range f.Symbols {
		ctx.symbol = s.Name
		d, st := r.doc(s.Doc, ctx)
		sym := symbolAnchor(i, j, s.Name)
		d.anchorExamples(sym)
		fv.Symbols = append(fv.Symbols, symbolView{
			Anchor:    sym,
			Name:      s.Name,
			Kind:      s.Kind,
			Exported:  s.Exported,
			Signature: s.Signature,
			Line:      s.Line,
			Status:    st,
			Changed:   r.lines.Touches(s.DocLine, s.EndLine) || d.Changed,
			Doc:       d,
			Coverage:  stats(lines, s.Line, s.EndLine),
		})
		fv.Status = merge(fv.Status, st)
	}
	return fv
}

// stats counts the lines from first to last (to the end when 0), or returns
// nil when none of them has code.
func stats(lines coverage.Lines, first, last int) *coverage.Stats {
	s := lines.Between(first, last)
	if s.Lines == 0 {
		return nil
	}
	return &s
}

// docSymbol is what stands for the name of a declaration in the results of a
// module comment or a Markdown file.
func docSymbol(markdown bool) string {
	if markdown {
		return "(document)"
	}
	return "(module)"
}

type failCtx struct {
	file   string
	symbol string
}

func (r *renderer) doc(d plan.Doc, ctx failCtx) (docView, string) {
	var dv docView
	status := none
	dv.Description, status = r.blocks(d.Description, ctx, status)
	dv.Changed = anyChanged(dv.Description)
	for _, t := range d.Tags {
		var tv tagView
		tv.Name, tv.Head = t.Name, t.Head
		tv.Changed = r.lines.Has(t.SourceLine)
		switch t.Name {
		case "param", "arg", "argument", "typeParam", "template":
			var desc string
			tv.Param, desc = splitParam(t.Head)
			tv.HeadHTML = inlineHTML(r.markdown(desc))
		case "example":
			tv.HeadHTML = inlineHTML(r.markdown(t.Head))
		default:
			if t.Head != "" {
				tv.HeadHTML = r.markdown(t.Head)
			}
		}
		tv.Blocks, status = r.blocks(t.Blocks, ctx, status)
		dv.Changed = dv.Changed || tv.Changed || anyChanged(tv.Blocks)
		switch t.Name {
		case "param", "arg", "argument", "typeParam", "template":
			dv.Params = append(dv.Params, tv)
		case "returns", "return", "throws", "exception":
			dv.Returns = append(dv.Returns, tv)
		case "example":
			dv.Examples = append(dv.Examples, tv)
		case "module", "file", "fileoverview":
			// The module tag itself carries no content worth showing.
			if len(tv.Blocks) > 0 || tv.Head != "" {
				dv.Other = append(dv.Other, tv)
			}
		default:
			dv.Other = append(dv.Other, tv)
		}
	}
	return dv, status
}

func (r *renderer) blocks(bs []plan.Block, ctx failCtx, status string) ([]blockView, string) {
	var out []blockView
	for _, b := range bs {
		bv := r.block(b, ctx)
		status = merge(status, bv.Status)
		out = append(out, bv)
	}
	return out, status
}

func (r *renderer) block(b plan.Block, ctx failCtx) blockView {
	bv := r.blockView(b, ctx)
	r.summary.Passed += bv.tally.passed
	r.summary.Failed += bv.tally.failed
	n := strings.Count(b.Text, "\n") + 1
	if b.Kind == "code" {
		// Lines removed right after the opening fence or before the closing
		// one change the block too.
		bv.Changed = r.lines.Touches(b.SourceLine-1, b.SourceLine+n)
	} else {
		bv.Changed = r.lines.Touches(b.SourceLine, b.SourceLine+n-1)
	}
	if bv.Changed && bv.IsCode {
		bv.ChangedLines = make([]bool, n)
		for i := range bv.ChangedLines {
			bv.ChangedLines[i] = r.lines.Has(b.SourceLine + i)
		}
		for i := range bv.Cases {
			bv.Cases[i].Changed = r.lines.Has(b.SourceLine + bv.Cases[i].Line)
		}
	}
	return bv
}

func (r *renderer) blockView(b plan.Block, ctx failCtx) blockView {
	if b.Kind != "code" {
		if ctx.symbol == docSymbol(true) {
			return blockView{HTML: r.markdownText(b)}
		}
		return blockView{HTML: r.markdown(b.Text)}
	}
	bv := blockView{
		IsCode:     true,
		Lang:       b.Lang,
		Info:       b.Info,
		Code:       b.Text,
		Line:       b.SourceLine,
		IsTest:     b.Lang == "test",
		CaseErrors: b.CaseErrors,
		Error:      b.Error,
	}
	markFail := func(msg string) {
		bv.Status = fail
		bv.tally = counts{failed: 1}
		r.fails = append(r.fails, Failure{File: ctx.file, Line: b.SourceLine, Symbol: ctx.symbol, Message: msg})
	}

	switch {
	case b.Skip != "":
		bv.Status = ignored
		r.summary.Ignored++
		return bv
	case b.Error != "":
		markFail(b.Error)
		// The cases of a test block that cannot run have all failed.
		bv.tally.failed = max(1, len(b.Cases)+len(b.CaseErrors))
		return bv
	case b.Job == "":
		if len(b.CaseErrors) > 0 {
			r.summary.CasesFailed += len(b.CaseErrors)
			markFail(b.CaseErrors[0].Error())
			// Each line that could not be parsed is a failed test.
			bv.tally.failed = len(b.CaseErrors)
		}
		return bv
	}

	res, ok := r.results[b.Job]
	if !ok {
		bv.Error = "not run"
		markFail("not run")
		bv.tally.failed = max(1, len(b.Cases)+len(b.CaseErrors))
		return bv
	}
	bv.Stdout, bv.Stderr, bv.DurationMs = res.Stdout, res.Stderr, res.DurationMs

	if !bv.IsTest {
		if res.Code == 0 {
			bv.Status = pass
			bv.tally = counts{passed: 1}
		} else {
			markFail(firstLine(res.Stderr, "exited with code %d", res.Code))
		}
		return bv
	}

	stdout, results := splitResults(res.Stdout)
	bv.Stdout = stdout
	byLine := map[int]caseResult{}
	for _, cr := range results {
		byLine[cr.Line] = cr
	}
	cases := counts{failed: len(b.CaseErrors)}
	for _, c := range b.Cases {
		name := c.Name
		if name == "" {
			name = b.Target
		}
		cv := caseView{Line: c.Line, Call: name + "(" + c.Args + ")", Expected: c.Expected}
		cr, ok := byLine[c.Line]
		switch {
		case !ok:
			cv.Status = fail
			cv.Error = "not run"
		case cr.Pass:
			cv.Status = pass
		default:
			cv.Status = fail
		}
		if ok {
			cv.Actual, cv.Error = cr.Actual, cr.Error
		}
		if cv.Status == pass {
			r.summary.CasesPassed++
			cases.passed++
		} else {
			r.summary.CasesFailed++
			cases.failed++
		}
		bv.Cases = append(bv.Cases, cv)
	}
	r.summary.CasesFailed += len(b.CaseErrors)

	// Each case is a test. A block that failed although every case passed,
	// as on a type error, is one failed test: its cases did not pass.
	switch {
	case res.Code != 0 && len(results) == 0:
		markFail(firstLine(res.Stderr, "exited with code %d", res.Code))
		bv.tally = cases
	case cases.failed > 0:
		markFail(caseFailureMessage(bv.Cases, b.CaseErrors))
		bv.tally = cases
	case res.Code != 0:
		// Every case passed at run time, but type checking failed.
		markFail(firstLine(res.Stderr, "exited with code %d", res.Code))
		bv.blockFailure = true
	default:
		bv.Status = pass
		bv.tally = cases
	}
	return bv
}

// anyChanged reports whether the diff changes one of the blocks.
func anyChanged(bs []blockView) bool {
	for _, b := range bs {
		if b.Changed {
			return true
		}
	}
	return false
}

func merge(a, b string) string {
	rank := map[string]int{none: 0, ignored: 1, pass: 2, fail: 3}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

// symbolAnchor is the anchor of the j-th declaration of the i-th file.
func symbolAnchor(i, j int, name string) string {
	return anchor("sym", i*10000+j, name)
}

func anchor(prefix string, i int, name string) string {
	var b strings.Builder
	b.WriteString(prefix)
	b.WriteString("-")
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}
	b.WriteString("-")
	b.WriteString(itoa(i))
	return b.String()
}
