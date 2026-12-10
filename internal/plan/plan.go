// Package plan turns documented modules into jobs: standalone programs the
// host runs (with Deno or Node.js) next to the documented file. Each
// runnable code block becomes one job.
package plan

import (
	"fmt"
	"path"
	"sort"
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
}

// File is one documented source file.
type File struct {
	Path    string      `json:"path"`
	Error   string      `json:"error,omitempty"`
	Doc     *Doc        `json:"doc,omitempty"`
	Symbols []SymbolDoc `json:"symbols"`
}

// SymbolDoc is a documented declaration.
type SymbolDoc struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Exported  bool   `json:"exported"`
	Signature string `json:"signature"`
	Line      int    `json:"line"`
	Doc       Doc    `json:"doc"`
}

// Doc is a JSDoc comment whose code blocks know their jobs.
type Doc struct {
	Description []Block `json:"description"`
	Tags        []Tag   `json:"tags"`
}

// Tag is one @tag.
type Tag struct {
	Name   string  `json:"name"`
	Head   string  `json:"head"`
	Blocks []Block `json:"blocks"`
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
	// Target is what a test block calls, e.g. "add".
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

var runnable = map[string]string{"js": ".js", "jsx": ".jsx", "ts": ".ts", "tsx": ".tsx", "test": ".ts"}

// Build parses every input and creates its jobs.
func Build(inputs []Input) *Plan {
	p := &Plan{Files: []File{}, Jobs: []Job{}}
	for _, in := range inputs {
		p.Files = append(p.Files, p.file(in))
	}
	return p
}

func (p *Plan) file(in Input) File {
	f := File{Path: in.Path, Symbols: []SymbolDoc{}}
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
			Doc:       p.doc(m, s, s.Doc, s.DocLine, module.with(s.Doc, s.DocLine)),
		})
	}
	return f
}

func (p *Plan) doc(m *extract.Module, sym *extract.Symbol, c jsdoc.Comment, docLine int, pre setup) Doc {
	d := Doc{Description: p.blocks(m, sym, c.Description, docLine, pre), Tags: []Tag{}}
	for _, t := range c.Tags {
		d.Tags = append(d.Tags, Tag{Name: t.Name, Head: t.Head, Blocks: p.blocks(m, sym, t.Body, docLine, pre)})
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
		blk.Cases, blk.CaseErrors = checkSyntax(job.Dir, blk.Cases, blk.CaseErrors)
		switch {
		case sym == nil:
			blk.Error = "a test block must document a function"
			return
		case sym.Call == "":
			blk.Error = sym.CallError
			return
		case len(blk.Cases) == 0:
			if len(blk.CaseErrors) == 0 {
				blk.Error = "the test block has no cases"
			}
			return
		case pre.err != "":
			blk.Error = pre.err
			return
		}
		blk.Target = sym.Name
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
	call := sym.Call
	if sym.CallDefault {
		extra = append(extra, "default as "+extract.DefaultImportName)
	} else if name, _, _ := strings.Cut(call, "."); pre.declared[name] != 0 {
		// The cases see the pretest block's name, but call the function.
		extra = append(extra, name+" as "+targetImportName)
		call = targetImportName + strings.TrimPrefix(sym.Call, name)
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
	emit(casesHarness, 0)
	emit("await __testscript_run([\n", 0)
	for _, c := range cases {
		expected := "undefined"
		if !c.Throws {
			// The newline keeps a trailing // comment from eating the ")".
			expected = "(" + c.Expected + "\n)"
		}
		emit(fmt.Sprintf("  { line: %d, throws: %t, run: () => %s(%s\n), expected: () => %s },\n",
			c.Line, c.Throws, call, c.Args, expected), sourceLine+c.Line)
	}
	emit("]);\n", 0)
	return b.String(), lines
}

// casesHarness runs the cases of a test block and prints the results. It
// runs under Deno and Node.js and needs no type definitions of either.
const casesHarness = `
type __TestscriptInspect = (v: unknown, options: Record<string, unknown>) => string;
const __testscript_host = globalThis as unknown as {
  Deno?: { inspect: __TestscriptInspect; exitCode: number };
  process?: { exitCode?: number };
  URL?: new (url: string) => object;
};
type __TestscriptCase = { line: number; throws: boolean; run: () => unknown; expected: () => unknown };

// The bytes of an object that does not have them as properties.
function __testscript_bytes(v: object): Uint8Array | undefined {
  if (v instanceof DataView) return new Uint8Array(v.buffer, v.byteOffset, v.byteLength);
  if (v instanceof ArrayBuffer || Object.prototype.toString.call(v) === "[object SharedArrayBuffer]") {
    return new Uint8Array(v as ArrayBuffer);
  }
  return undefined;
}

// Whether each entry of a equals a different entry of b, in any order.
function __testscript_equal_entries(a: unknown[], b: unknown[], seen: Map<object, object>): boolean {
  const rest = [...b];
  return a.every((x) => {
    // A failed attempt must not leave its assumptions in seen.
    const i = rest.findIndex((y) => __testscript_equal(x, y, new Map(seen)));
    if (i >= 0) rest.splice(i, 1);
    return i >= 0;
  });
}

function __testscript_equal(a: unknown, b: unknown, seen = new Map<object, object>()): boolean {
  if (Object.is(a, b)) return true;
  if (typeof a !== "object" || typeof b !== "object" || a === null || b === null) return false;
  if (Object.getPrototypeOf(a) !== Object.getPrototypeOf(b)) return false;
  if (seen.get(a) === b) return true;
  seen.set(a, b);
  if (a instanceof Date) return a.getTime() === (b as Date).getTime();
  if (a instanceof RegExp) return String(a) === String(b);
  if (a instanceof Number || a instanceof String || a instanceof Boolean) return Object.is(a.valueOf(), b.valueOf());
  if (__testscript_host.URL && a instanceof __testscript_host.URL) return String(a) === String(b);
  const bytes = __testscript_bytes(a), others = __testscript_bytes(b);
  if (bytes && others) return bytes.length === others.length && bytes.every((x, i) => x === others[i]);
  if (a instanceof Map) {
    const m = b as Map<unknown, unknown>;
    if (a.size !== m.size) return false;
    const isObject = ([k]: [unknown, unknown]) => typeof k === "object" && k !== null;
    for (const e of a) if (!isObject(e) && (!m.has(e[0]) || !__testscript_equal(e[1], m.get(e[0]), seen))) return false;
    return __testscript_equal_entries([...a].filter(isObject), [...m].filter(isObject), seen);
  }
  if (a instanceof Set) {
    const s = b as Set<unknown>;
    if (a.size !== s.size) return false;
    const isObject = (v: unknown) => typeof v === "object" && v !== null;
    for (const v of a) if (!isObject(v) && !s.has(v)) return false;
    return __testscript_equal_entries([...a].filter(isObject), [...s].filter(isObject), seen);
  }
  const ka = Reflect.ownKeys(a), kb = Reflect.ownKeys(b);
  if (ka.length !== kb.length) return false;
  for (const k of ka) {
    if (!Object.prototype.hasOwnProperty.call(b, k)) return false;
    if (!__testscript_equal((a as Record<PropertyKey, unknown>)[k], (b as Record<PropertyKey, unknown>)[k], seen)) return false;
  }
  return true;
}

let __testscript_inspect: __TestscriptInspect;

function __testscript_show(v: unknown): string {
  return __testscript_inspect(v, __testscript_host.Deno
    ? { depth: 8, colors: false, strAbbreviateSize: 1000, iterableLimit: 200 }
    : { depth: 8, colors: false, maxStringLength: 1000, maxArrayLength: 200 });
}

async function __testscript_run(cases: __TestscriptCase[]): Promise<void> {
  if (__testscript_host.Deno) {
    __testscript_inspect = __testscript_host.Deno.inspect;
  } else {
    // A variable specifier keeps type checkers from needing @types/node.
    const util = "node:util";
    __testscript_inspect = (await import(util)).inspect;
  }
  const results = [];
  for (const c of cases) {
    const r: { line: number; pass: boolean; actual?: string; error?: string } = { line: c.line, pass: false };
    try {
      let actual = c.run();
      if (actual instanceof Promise) actual = await actual;
      if (c.throws) {
        r.actual = __testscript_show(actual);
        r.error = "expected to throw, but returned";
      } else {
        let expected = c.expected();
        if (expected instanceof Promise) expected = await expected;
        r.actual = __testscript_show(actual);
        r.pass = __testscript_equal(actual, expected);
      }
    } catch (e) {
      if (c.throws) {
        r.pass = true;
        r.actual = "throws " + (e instanceof Error ? String(e) : __testscript_show(e));
      } else {
        r.error = e instanceof Error ? (e.stack ?? String(e)) : __testscript_show(e);
      }
    }
    results.push(r);
  }
  if (results.some((r) => !r.pass)) {
    if (__testscript_host.Deno) __testscript_host.Deno.exitCode = 1;
    else if (__testscript_host.process) __testscript_host.process.exitCode = 1;
  }
  console.log(` + "`" + `\x00testscript:result:${JSON.stringify(results)}` + "`" + `);
}

`
