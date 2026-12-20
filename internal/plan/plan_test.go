package plan

import (
	"slices"
	"strings"
	"testing"
)

const src = `/**
 * Adds.
 *
 * ` + "```test" + `
 * (1, 2): 3
 * (1 2): 3
 * ` + "```" + `
 *
 * ` + "```ts" + `
 * import { add } from "./math.ts";
 * console.log(add(1, 2));
 * ` + "```" + `
 *
 * ` + "```ts ignore" + `
 * nope
 * ` + "```" + `
 */
export function add(a: number, b: number): number { return a + b; }
export interface Opts {}
`

func TestBuild(t *testing.T) {
	p := Build([]Input{{Path: "/w/math.ts", Text: src}})
	if len(p.Files) != 1 || len(p.Files[0].Symbols) != 1 {
		t.Fatalf("files = %#v", p.Files)
	}
	if len(p.Jobs) != 2 {
		t.Fatalf("jobs = %#v", p.Jobs)
	}

	cases := p.Jobs[0]
	if cases.Kind != "cases" || cases.Dir != "/w" || cases.Ext != ".ts" || cases.Line != 5 {
		t.Errorf("cases job = %+v", cases)
	}
	if !strings.Contains(cases.Code, `import { type Opts, add } from "./math.ts";`) {
		t.Errorf("cases job does not import the module:\n%s", cases.Code)
	}
	if !strings.Contains(cases.Code, "run: () => add(1, 2\n)") {
		t.Errorf("cases job does not call add:\n%s", cases.Code)
	}
	blocks := p.Files[0].Symbols[0].Doc.Description
	test := blocks[1]
	if len(test.Cases) != 1 || len(test.CaseErrors) != 1 || test.CaseErrors[0].Line != 1 {
		t.Errorf("a case with a syntax error must become a case error: %+v", test)
	}
	// The generated call line maps back to the case's line.
	codeLines := strings.Split(cases.Code, "\n")
	for i, l := range codeLines {
		if strings.Contains(l, "run: () => add(1, 2") && cases.Lines[i] != 5 {
			t.Errorf("line %d maps to %d, want 5", i+1, cases.Lines[i])
		}
	}

	snippet := p.Jobs[1]
	// add is imported by the snippet itself, so only Opts is added.
	if !strings.HasPrefix(snippet.Code, "// @ts-ignore: unused imports\n"+`import { type Opts } from "./math.ts";`+"\n"+`import { add } from "./math.ts";`) {
		t.Errorf("snippet code:\n%s", snippet.Code)
	}
	if snippet.Lines[2] != 10 || snippet.Lines[3] != 11 {
		t.Errorf("snippet lines = %v", snippet.Lines)
	}

	ignored := blocks[len(blocks)-1]
	if ignored.Skip != "ignore" || ignored.Job != "" {
		t.Errorf("ignored block = %+v", ignored)
	}
}

func TestImportSpecifier(t *testing.T) {
	p := Build([]Input{{Path: "/w/a#b?c%20日本.ts", Text: src}})
	if want := `from "./a%23b%3Fc%2520日本.ts";`; !strings.Contains(p.Jobs[0].Code, want) {
		t.Errorf("program lacks %s:\n%s", want, p.Jobs[0].Code)
	}
}

func fenced(info, code string) string {
	return " * ```" + info + "\n * " + strings.ReplaceAll(code, "\n", "\n * ") + "\n * ```\n"
}

func TestPretest(t *testing.T) {
	text := "/**\n" + fenced("ts pretest", "const one = 1") + " * @module\n */\n\n" + // line 3
		"/**\n" + fenced("test", "(one): two") + // line 10
		" * @example\n" + fenced("ts pretest", "\nconst two = 2, add = 0;") + // line 14
		fenced("ts", "console.log(1);") + " */\n" +
		"export function add(a: number): number { return a + 1; }\n"
	p := Build([]Input{{Path: "/w/m.ts", Text: text}})
	if len(p.Jobs) != 2 || p.Jobs[0].Kind != "cases" || p.Jobs[1].Kind != "snippet" {
		t.Fatalf("jobs = %+v", p.Jobs)
	}
	job := p.Jobs[0]
	// The pretest block hides add from the cases, but not from the call.
	for _, want := range []string{`import { add as __testscript_target } from "./m.ts";`, "run: () => __testscript_target(one\n)"} {
		if !strings.Contains(job.Code, want) {
			t.Errorf("program lacks %s:\n%s", want, job.Code)
		}
	}
	if strings.Index(job.Code, "const one") > strings.Index(job.Code, "const two") {
		t.Error("the module's pretest block must come first")
	}
	want := map[string]int{"const one = 1": 3, "const two = 2, add = 0;": 15}
	for i, l := range strings.Split(job.Code, "\n") {
		if line, ok := want[l]; ok {
			delete(want, l)
			if job.Lines[i] != line {
				t.Errorf("%s maps to line %d, want %d", l, job.Lines[i], line)
			}
		}
	}
	if len(want) > 0 {
		t.Errorf("program lacks %v:\n%s", want, job.Code)
	}
	if strings.Contains(p.Jobs[1].Code, "const one") {
		t.Errorf("a pretest block must not affect snippets:\n%s", p.Jobs[1].Code)
	}
}

func TestPretestErrors(t *testing.T) {
	const test = "(1): 1"
	for _, tt := range []struct {
		name, module, doc string
		// The errors of the module's and the symbol's blocks, in order.
		want []string
	}{
		{"syntax", "", fenced("ts pretest", "const a = 1;\nconst = 2;") + fenced("test", test),
			[]string{"", "pretest block, line 4: "}},
		{"duplicate", fenced("ts pretest", "const a = 1;"), fenced("ts pretest", `import { a } from "./a.ts";`) + fenced("test", test),
			[]string{"", "", "pretest block, line 9: a is already declared by the pretest block at line 3"}},
		{"unused", "", fenced("ts pretest", "const a = 1;"), []string{"no test block uses this pretest block"}},
		{"unused in module", fenced("ts pretest", "const a = 1;"), "", []string{"no test block uses this pretest block"}},
		{"used by an ignored block", "", fenced("ts pretest", "const a = 1;") + fenced("test ignore", test), []string{"", ""}},
		{"ignored", "", fenced("ts pretest ignore", "const = 1;") + fenced("test", test), []string{"", ""}},
		{"tsx", "", fenced("tsx pretest", "const a = 1;") + fenced("test", test),
			[]string{"a pretest block must be ts or js, not tsx", ""}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			text := "/**\n" + tt.doc + " */\nexport function f(a: number): number { return a; }\n"
			if tt.module != "" {
				text = "/**\n" + tt.module + " * @module\n */\n" + text
			}
			f := Build([]Input{{Path: "/w/m.ts", Text: text}}).Files[0]
			var blocks []Block
			if f.Doc != nil {
				blocks = append(blocks, f.Doc.Description...)
			}
			for _, s := range f.Symbols {
				blocks = append(blocks, s.Doc.Description...)
			}
			if len(blocks) != len(tt.want) {
				t.Fatalf("blocks = %+v", blocks)
			}
			for i, b := range blocks {
				if !strings.HasPrefix(b.Error, tt.want[i]) || (tt.want[i] == "") != (b.Error == "") {
					t.Errorf("block %d: error = %q, want %q", i, b.Error, tt.want[i])
				}
			}
		})
	}
}

func TestNamedCalls(t *testing.T) {
	text := "/**\n" + fenced("test", "add(1, 2): 3\nP.of(1): 1\n(1): 2\nnope(1): 1\nT(1): 1\nadd(1 2): 3") + " * @module\n */\n\n" + // line 3
		"/**\n" + fenced("test", "(1, 2): 3\nP.of(2): 2") + " */\n" +
		"export function add(a: number, b: number): number { return a + b; }\n" +
		"/**\n" + fenced("test", "P.of(3): 3") + " */\n" +
		"export class P { static of(n: number) { return n; } }\n" +
		"export interface T {}\n"
	p := Build([]Input{{Path: "/w/m.ts", Text: text}})
	if len(p.Jobs) != 3 {
		t.Fatalf("jobs = %+v", p.Jobs)
	}
	for i, want := range [][]string{{"add(1, 2", "P.of(1"}, {"add(1, 2", "P.of(2"}, {"P.of(3"}} {
		for _, call := range want {
			if !strings.Contains(p.Jobs[i].Code, "run: () => "+call+"\n)") {
				t.Errorf("job %d does not call %s):\n%s", i, call, p.Jobs[i].Code)
			}
		}
	}
	blk := p.Files[0].Doc.Description[0]
	want := []string{
		"a test block in a module comment must name what it calls, as in `add(1, 2): 3`",
		"nope is not a named export of m.ts",
		"T is only a type, so a test block cannot call it",
		"", // the syntax error
	}
	if blk.Error != "" || len(blk.Cases) != 2 || len(blk.CaseErrors) != len(want) {
		t.Fatalf("block = %+v", blk)
	}
	for i, e := range blk.CaseErrors {
		if e.Line != i+2 || want[i] != "" && e.Message != want[i] {
			t.Errorf("error %d = %+v, want %q", i, e, want[i])
		}
	}
}

func TestNoTarget(t *testing.T) {
	text := "/**\n" + fenced("test", "(1): 1") + " * @module\n */\n/**\n" + fenced("test", "(1): 1") + " */\nexport class C {}\n"
	f := Build([]Input{{Path: "/w/m.ts", Text: text}}).Files[0]
	if got := f.Doc.Description[0].Error; !strings.HasPrefix(got, "a test block in a module comment must name") {
		t.Errorf("module: error = %q", got)
	}
	if got := f.Symbols[0].Doc.Description[0].Error; got != "a test block needs a function, but C is a class" {
		t.Errorf("class: error = %q", got)
	}
}

func TestNamedCallsWithPretest(t *testing.T) {
	text := "/**\n" + fenced("ts pretest", "const f = 1, g = 2;") + fenced("test", "f(f): 1\ng.h(g): 2\nf(g): 2\nk(1): 1\n(1): 1") + " */\n" +
		"export default function d(n: number) { return n; }\n" +
		"export const f = d, k = d, g = { h: d };\n"
	code := Build([]Input{{Path: "/w/m.ts", Text: text}}).Jobs[0].Code
	for _, want := range []string{
		`import { k, f as __testscript_target, g as __testscript_target2, default as __testscript_default } from "./m.ts";`,
		"() => __testscript_target(f\n)", "() => __testscript_target2.h(g\n)", "() => __testscript_target(g\n)",
		"() => k(1\n)", "() => __testscript_default(1\n)",
	} {
		if !strings.Contains(code, want) {
			t.Errorf("program lacks %s:\n%s", want, code)
		}
	}
}

func TestMarkdown(t *testing.T) {
	fence := func(info, code string) string { return "```" + info + "\n" + code + "\n```\n" }
	text := fence("test", "add(1, 2): 3\nP.of(1): 1\nnope(1): 1\n(1): 1") + // line 2
		fence("ts pretest", `import { add, P } from "./m.ts";`) + // line 8
		fence("ts", "const a = 1;") // line 11
	p := Build([]Input{{Path: "/w/README.md", Text: text}})
	f := p.Files[0]
	if !f.Markdown || f.Error != "" || len(f.Symbols) != 0 || len(p.Jobs) != 2 {
		t.Fatalf("file = %+v, jobs = %+v", f, p.Jobs)
	}
	cases, snippet := p.Jobs[0], p.Jobs[1]
	if cases.Line != 2 || !strings.HasPrefix(cases.Code, "import { add, P } from \"./m.ts\";\n") || cases.Lines[0] != 8 ||
		!strings.Contains(cases.Code, "() => add(1, 2\n)") || !strings.Contains(cases.Code, "() => P.of(1\n)") {
		t.Errorf("cases = %+v", cases)
	}
	if snippet.Code != "const a = 1;\n" || snippet.Lines[0] != 11 {
		t.Errorf("snippet = %+v", snippet)
	}
	var got []string
	for _, e := range f.Doc.Description[0].CaseErrors {
		got = append(got, e.Message)
	}
	want := []string{
		"nope is not declared: import it in a `ts pretest` block",
		"a test block in a Markdown file must name what it calls, as in `add(1, 2): 3`",
	}
	if !slices.Equal(got, want) {
		t.Errorf("errors = %q, want %q", got, want)
	}

	// Without any name, the errors still have their lines.
	p = Build([]Input{{Path: "/w/a.md", Text: fence("test", "\n(1): 1\n(2): 2")}})
	if b := p.Files[0].Doc.Description[0]; b.Error != "" || len(b.CaseErrors) != 2 || b.CaseErrors[0].Line != 1 {
		t.Errorf("block = %+v", b)
	}

	// The error in the pretest block explains why add is not known.
	p = Build([]Input{{Path: "/w/a.MD", Text: fence("ts pretest", "import {") + fence("test", "add(1): 1")}})
	if b := p.Files[0].Doc.Description[1]; !strings.HasPrefix(b.Error, "pretest block, line 2: ") || len(b.CaseErrors) != 0 {
		t.Errorf("block = %+v", b)
	}
}
