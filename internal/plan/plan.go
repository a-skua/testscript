// Package plan turns documented modules into jobs: standalone programs the
// host runs (with Deno or Node.js) next to the documented file. Each
// runnable code block becomes one job.
package plan

import (
	_ "embed"
	"fmt"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/a-skua/testscript/internal/extract"
	"github.com/a-skua/testscript/internal/jsdoc"
	"github.com/a-skua/testscript/internal/testblock"
)

// Input is one source file to document.
type Input struct {
	// Path is an absolute, slash-separated path.
	Path string `json:"path"`
	Text string `json:"text"`
}

// Plan is the documentation model plus the jobs to run.
type Plan struct {
	Files []File `json:"files"`
	Jobs  []Job  `json:"jobs"`
	// Harness is a TypeScript module. The code of "cases" jobs calls its
	// export run as __testscript_run. The host, which knows where it writes
	// the module, adds the import.
	Harness string `json:"harness"`
}

// File is one documented source file.
type File struct {
	Path  string `json:"path"`
	Error string `json:"error,omitempty"`
	// Markdown is set for a Markdown file: Doc is the whole file, and there
	// are no symbols.
	Markdown bool        `json:"markdown,omitempty"`
	Doc      *Doc        `json:"doc,omitempty"`
	Symbols  []SymbolDoc `json:"symbols"`
}

// SymbolDoc is a documented declaration.
type SymbolDoc struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Exported  bool   `json:"exported"`
	Signature string `json:"signature"`
	Line      int    `json:"line"`
	// DocLine and EndLine are the 1-based lines where the JSDoc comment
	// starts and the declaration ends.
	DocLine int `json:"docLine"`
	EndLine int `json:"endLine"`
	Doc     Doc `json:"doc"`
}

// Doc is a JSDoc comment whose code blocks know their jobs.
type Doc struct {
	Description []Block `json:"description"`
	Tags        []Tag   `json:"tags"`
}

// Tag is one @tag.
type Tag struct {
	Name string `json:"name"`
	Head string `json:"head"`
	// SourceLine is the 1-based line of the tag in the documented file.
	SourceLine int     `json:"sourceLine"`
	Blocks     []Block `json:"blocks"`
}

// Block is markdown text or a code block.
type Block struct {
	jsdoc.Block
	// SourceLine is the 1-based line of the block's first content line in
	// the documented file.
	SourceLine int `json:"sourceLine"`
	// Job is the id of the job running this block, if any.
	Job string `json:"job,omitempty"`
	// Skip explains why a runnable-looking block is not run.
	Skip string `json:"skip,omitempty"`
	// Target is what the cases of a test block without a name call, e.g.
	// "add". Empty when there is no such function.
	Target string `json:"target,omitempty"`
	// Cases are the parsed lines of a test block.
	Cases []testblock.Case `json:"cases,omitempty"`
	// CaseErrors are the lines of a test block that could not be parsed.
	CaseErrors []testblock.Error `json:"caseErrors,omitempty"`
	// Error is set when the block cannot run at all (e.g. a test block on
	// something that is not a function).
	Error string `json:"error,omitempty"`
}

// Job is a program for the host to run with `deno run --check`, or with
// `node` after type checking it with tsc. The program works under both.
type Job struct {
	ID string `json:"id"`
	// Dir is the directory to write the program to (the documented file's
	// directory, so that relative imports in snippets work).
	Dir string `json:"dir"`
	// Ext is the program's file extension, e.g. ".ts".
	Ext  string `json:"ext"`
	Code string `json:"code"`
	// Lines maps the 1-based lines of Code to lines of the documented file
	// (Lines[i] is the source line of line i+1, 0 when there is none), so
	// that the host can point error messages at the documentation.
	Lines []int `json:"lines"`
	// Kind is "snippet" (pass = exits with 0) or "cases" (the program
	// prints a result line, see ResultMarker).
	Kind string `json:"kind"`
	// File and Line locate the block in the source, for messages.
	File string `json:"file"`
	Line int    `json:"line"`
}

// ResultMarker prefixes the line on which a "cases" job prints its results
// as JSON.
const ResultMarker = "\x00testscript:result:"

//go:embed harness.ts
var harnessSource string

// The project's compiler options are not meant for the harness, which
// `deno task check:types` checks.
var harness = "// @ts-nocheck: not part of the project\n" + harnessSource

var runnable = map[string]string{"js": ".js", "jsx": ".jsx", "ts": ".ts", "tsx": ".tsx", "test": ".ts"}

// Build parses every input and creates its jobs.
func Build(inputs []Input) *Plan {
	p := &Plan{Files: []File{}, Jobs: []Job{}, Harness: harness}
	for _, in := range inputs {
		p.Files = append(p.Files, p.file(in))
	}
	return p
}

func (p *Plan) file(in Input) File {
	f := File{Path: in.Path, Symbols: []SymbolDoc{}}
	if isMarkdown(in.Path) {
		// A module without exports, whose comment starts on line 1.
		c := jsdoc.ParseMarkdown(in.Text)
		d := p.doc(&extract.Module{Path: in.Path}, nil, c, 1, setup{}.with(c, 1))
		f.Markdown, f.Doc = true, &d
		return f
	}
	m, err := extract.Parse(in.Path, in.Text)
	if err != nil {
		f.Error = err.Error()
		return f
	}
	var module setup
	if m.Doc != nil {
		module = module.with(*m.Doc, m.DocLine)
		for _, s := range m.Symbols {
			module.used = module.used || hasTest(s.Doc)
		}
		d := p.doc(m, nil, *m.Doc, m.DocLine, module)
		f.Doc = &d
	}
	for i := range m.Symbols {
		s := &m.Symbols[i]
		f.Symbols = append(f.Symbols, SymbolDoc{
			Name:      s.Name,
			Kind:      s.Kind,
			Exported:  s.Exported,
			Signature: s.Signature,
			Line:      s.Line,
			DocLine:   s.DocLine,
			EndLine:   s.EndLine,
			Doc:       p.doc(m, s, s.Doc, s.DocLine, module.with(s.Doc, s.DocLine)),
		})
	}
	return f
}

// isMarkdown reports whether a file is Markdown, by its name.
func isMarkdown(file string) bool {
	ext := strings.ToLower(path.Ext(file))
	return ext == ".md" || ext == ".markdown"
}

func (p *Plan) doc(m *extract.Module, sym *extract.Symbol, c jsdoc.Comment, docLine int, pre setup) Doc {
	d := Doc{Description: p.blocks(m, sym, c.Description, docLine, pre), Tags: []Tag{}}
	for _, t := range c.Tags {
		d.Tags = append(d.Tags, Tag{Name: t.Name, Head: t.Head, SourceLine: docLine + t.Line, Blocks: p.blocks(m, sym, t.Body, docLine, pre)})
	}
	return d
}

func (p *Plan) blocks(m *extract.Module, sym *extract.Symbol, sec jsdoc.Section, docLine int, pre setup) []Block {
	out := []Block{}
	for _, b := range sec.Blocks {
		blk := Block{Block: b, SourceLine: docLine + b.Line}
		if b.Kind == "code" {
			p.code(m, sym, &blk, pre)
		}
		out = append(out, blk)
	}
	return out
}

func (p *Plan) code(m *extract.Module, sym *extract.Symbol, blk *Block, pre setup) {
	ext, ok := runnable[blk.Lang]
	if !ok {
		return
	}
	if blk.HasAttr("ignore") {
		blk.Skip = "ignore"
		return
	}
	if isPretest(blk.Block) {
		pretest(blk, pre.used)
		return
	}
	job := Job{
		ID:   fmt.Sprintf("job%d", len(p.Jobs)+1),
		Dir:  path.Dir(m.Path),
		Ext:  ext,
		Kind: "snippet",
		File: m.Path,
		Line: blk.SourceLine,
	}

	if blk.Lang == "test" {
		blk.Cases, blk.CaseErrors = testblock.Parse(blk.Text)
		noTarget := targetError(m, sym)
		if noTarget != "" && !isMarkdown(m.Path) && len(blk.Cases) > 0 && !hasNamed(blk.Cases) {
			blk.Error = noTarget
			return
		}
		blk.Cases, blk.CaseErrors = checkTargets(m, pre, noTarget, blk.Cases, blk.CaseErrors)
		blk.Cases, blk.CaseErrors = checkSyntax(job.Dir, blk.Cases, blk.CaseErrors)
		switch {
		case len(blk.Cases) == 0:
			if len(blk.CaseErrors) == 0 {
				blk.Error = "the test block has no cases"
			}
			return
		case pre.err != "":
			blk.Error = pre.err
			return
		}
		if noTarget == "" {
			blk.Target = sym.Name
		}
		job.Kind = "cases"
		job.Code, job.Lines = casesProgram(m, sym, blk.Cases, blk.SourceLine, pre)
	} else {
		code, lines, err := snippetProgram(m, job, blk.Text, blk.SourceLine)
		if err != nil {
			blk.Error = err.Error()
			return
		}
		job.Code, job.Lines = code, lines
	}
	blk.Job = job.ID
	p.Jobs = append(p.Jobs, job)
}

// targetError explains why a case without a name has no function to call, or
// is "" when it has one. sym is nil in a module comment and in Markdown.
func targetError(m *extract.Module, sym *extract.Symbol) string {
	switch {
	case isMarkdown(m.Path):
		return "a test block in a Markdown file must name what it calls, as in `add(1, 2): 3`"
	case sym == nil:
		return "a test block in a module comment must name what it calls, as in `add(1, 2): 3`"
	case sym.Call == "":
		return sym.CallError
	}
	return ""
}

func hasNamed(cases []testblock.Case) bool {
	for _, c := range cases {
		if c.Name != "" {
			return true
		}
	}
	return false
}

// checkTargets moves the cases that have nothing to call to the errors: those
// without a name when noTarget says why there is no documented function, and
// those whose name cannot be called.
func checkTargets(m *extract.Module, pre setup, noTarget string, cases []testblock.Case, errs []testblock.Error) ([]testblock.Case, []testblock.Error) {
	var ok []testblock.Case
	for _, c := range cases {
		msg := noTarget
		if c.Name != "" {
			msg = nameError(m, pre, c.Name)
		}
		if msg != "" {
			errs = append(errs, testblock.Error{Line: c.Line, Source: c.Source, Message: msg})
			continue
		}
		ok = append(ok, c)
	}
	return ok, errs
}

// nameError explains why a case cannot call the dotted path name, or is ""
// when it can: it must start with an export or, in Markdown, with a name of a
// pretest block. Whether that has the members, and whether they are functions,
// is up to the type checker and the run.
func nameError(m *extract.Module, pre setup, name string) string {
	root, _, _ := strings.Cut(name, ".")
	if isMarkdown(m.Path) {
		// With an error in the pretest blocks, not all names are known. That
		// error is reported instead.
		if pre.declared[root] != 0 || pre.err != "" {
			return ""
		}
		return root + " is not declared: import it in a `ts pretest` block"
	}
	for _, e := range m.Exports {
		if e.Name != root {
			continue
		}
		if e.Type {
			return root + " is only a type, so a test block cannot call it"
		}
		return ""
	}
	return root + " is not a named export of " + path.Base(m.Path)
}

// checkSyntax moves the cases whose arguments or expected value do not
// parse to the errors, so that one typo does not break the whole block.
func checkSyntax(dir string, cases []testblock.Case, errs []testblock.Error) ([]testblock.Case, []testblock.Error) {
	var ok []testblock.Case
	for _, c := range cases {
		code := "f(" + c.Args + "\n);\n"
		if !c.Throws {
			code += "(" + c.Expected + "\n);\n"
		}
		if msg := extract.SyntaxError(path.Join(dir, "__testscript_case.ts"), code); msg != "" {
			errs = append(errs, testblock.Error{Line: c.Line, Source: c.Source, Message: msg})
			continue
		}
		ok = append(ok, c)
	}
	sort.Slice(errs, func(i, j int) bool { return errs[i].Line < errs[j].Line })
	return ok, errs
}

// specifierEscaper escapes what a module specifier, being a URL, would not
// take as part of the file name.
var specifierEscaper = strings.NewReplacer("%", "%25", "#", "%23", "?", "%3F")

// importLine imports every export of m that the program does not declare
// itself, the way `deno test --doc` does.
func importLine(m *extract.Module, declared map[string]bool, typesAllowed bool, extra ...string) string {
	var names []string
	for _, e := range m.Exports {
		if declared[e.Name] {
			continue
		}
		if e.Type {
			if !typesAllowed {
				continue
			}
			names = append(names, "type "+e.Name)
			continue
		}
		names = append(names, e.Name)
	}
	names = append(names, extra...)
	if len(names) == 0 {
		return ""
	}
	line := fmt.Sprintf("import { %s } from %q;\n", strings.Join(names, ", "), "./"+specifierEscaper.Replace(path.Base(m.Path)))
	if typesAllowed {
		// Few programs use every import, which noUnusedLocals rejects. An
		// import that is really wrong still fails at run time.
		line = "// @ts-ignore: unused imports\n" + line
	}
	return line
}

func snippetProgram(m *extract.Module, job Job, code string, sourceLine int) (string, []int, error) {
	declared, err := extract.DeclaredNames(path.Join(job.Dir, "__testscript_snippet"+job.Ext), code)
	if err != nil {
		return "", nil, err
	}
	isTS := job.Ext == ".ts" || job.Ext == ".tsx"
	imports := importLine(m, declared, isTS)
	lines := make([]int, strings.Count(imports, "\n"))
	for i := range strings.Count(code, "\n") + 1 {
		lines = append(lines, sourceLine+i)
	}
	return imports + code + "\n", lines, nil
}

func casesProgram(m *extract.Module, sym *extract.Symbol, cases []testblock.Case, sourceLine int, pre setup) (string, []int) {
	var b strings.Builder
	var lines []int
	emit := func(s string, line int) {
		b.WriteString(s)
		for range strings.Count(s, "\n") {
			lines = append(lines, line)
		}
	}
	var extra []string
	hidden := map[string]string{} // export -> local name
	calls := make([]string, len(cases))
	for i, c := range cases {
		call := c.Name
		if call == "" {
			call = sym.Call
			if sym.CallDefault {
				if spec := "default as " + extract.DefaultImportName; !slices.Contains(extra, spec) {
					extra = append(extra, spec)
				}
				calls[i] = call
				continue
			}
		}
		if name, _, _ := strings.Cut(call, "."); pre.declared[name] != 0 && !isMarkdown(m.Path) {
			// The cases see the pretest block's name, but call the export.
			if hidden[name] == "" {
				hidden[name] = targetImportName
				if n := len(hidden); n > 1 {
					hidden[name] += strconv.Itoa(n)
				}
				extra = append(extra, name+" as "+hidden[name])
			}
			call = hidden[name] + strings.TrimPrefix(call, name)
		}
		calls[i] = call
	}
	declared := map[string]bool{}
	for name := range pre.declared {
		declared[name] = true
	}
	emit(importLine(m, declared, true, extra...), 0)
	for _, b := range pre.blocks {
		for i, l := range strings.Split(b.text, "\n") {
			emit(l+"\n", b.line+i)
		}
		// The next block may start with "(" or "[".
		emit(";\n", 0)
	}
	emit(pre.markUsed(), 0)
	emit("await __testscript_run([\n", 0)
	for i, c := range cases {
		expected := "undefined"
		if !c.Throws {
			// The newline keeps a trailing // comment from eating the ")".
			expected = "(" + c.Expected + "\n)"
		}
		emit(fmt.Sprintf("  { line: %d, throws: %t, run: () => %s(%s\n), expected: () => %s },\n",
			c.Line, c.Throws, calls[i], c.Args, expected), sourceLine+c.Line)
	}
	emit("]);\n", 0)
	return b.String(), lines
}
