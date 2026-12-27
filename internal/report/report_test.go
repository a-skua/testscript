package report

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/a-skua/testscript/internal/coverage"
	"github.com/a-skua/testscript/internal/plan"
)

const src = "/**\n * Adds `a` and `b`.\n *\n * ```test\n * (1, 2): 3\n * (2, 2): 5\n * ```\n *\n * ```ts\n * console.log(add(1, 1));\n * ```\n * @param a - the <left> one\n */\nexport function add(a: number, b: number) { return a + b; }\n"

func TestRender(t *testing.T) {
	p := plan.Build([]plan.Input{{Path: "/w/math.ts", Text: src}})
	results := []Result{
		{ID: "job1", Code: 1, Stdout: "hello\n" + plan.ResultMarker + `[{"line":0,"pass":true,"actual":"3"},{"line":1,"pass":false,"actual":"4"}]` + "\n"},
		{ID: "job2", Code: 0, Stdout: "2\n"},
	}
	out, err := Render(p, results, Meta{Title: "t", Root: "/w"}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	// The summary counts tests: each case of the test block, and the snippet.
	want := Summary{Passed: 2, Failed: 1, CasesPassed: 1, CasesFailed: 1}
	if out.Summary != want {
		t.Errorf("summary = %+v, want %+v", out.Summary, want)
	}
	if len(out.Failures) != 1 || out.Failures[0].File != "math.ts" || out.Failures[0].Line != 5 ||
		out.Failures[0].Message != "add(2, 2): expected 5, got 4" {
		t.Errorf("failures = %+v", out.Failures)
	}
	for _, s := range []string{
		"<code>a</code>",              // markdown rendered
		"the &lt;left&gt; one",        // tag text escaped
		"<pre>hello\n</pre>",          // stdout kept, marker removed
		"<pre>2\n</pre>",              // snippet stdout
		`<span class="verdict fail">`, // overall verdict
	} {
		if !strings.Contains(out.Content, s) {
			t.Errorf("HTML lacks %q", s)
		}
	}
	if strings.Contains(out.Content, "testscript:result") {
		t.Error("HTML contains the result marker")
	}
}

func TestRenderDiffOfModuleTag(t *testing.T) {
	// A module comment with only a tag, which is not shown.
	p := plan.Build([]plan.Input{{Path: "/w/m.ts", Text: "/**\n * @module\n */\nexport const x = 1;\n"}})
	out, err := Render(p, nil, Meta{Root: "/w"}, Options{Diff: "+++ m.ts\n@@ -2 +2 @@\n-x\n+y\n"})
	if err != nil {
		t.Fatal(err)
	}
	if want := `<span class="badge changed">1 changed</span>`; !strings.Contains(out.Content, want) {
		t.Errorf("HTML lacks %q", want)
	}
}

// The version of testscript stays in the report when the title is one's own
// (#54).
func TestRenderVersionWithTitle(t *testing.T) {
	p := plan.Build([]plan.Input{{Path: "/w/math.ts", Text: src}})
	meta := Meta{Title: "My docs", TestscriptVersion: "1.2.3", Root: "/w"}
	html, err := Render(p, nil, meta, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"<title>My docs</title>", "testscript 1.2.3"} {
		if !strings.Contains(html.Content, s) {
			t.Errorf("HTML lacks %q", s)
		}
	}
	js, err := Render(p, nil, meta, Options{Format: FormatJSON})
	if err != nil {
		t.Fatal(err)
	}
	var got jsonReport
	if err := json.Unmarshal([]byte(js.Content), &got); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, js.Content)
	}
	if got.Meta != meta {
		t.Errorf("meta = %+v, want %+v", got.Meta, meta)
	}
}

func TestFirstLine(t *testing.T) {
	for _, tt := range []struct{ name, stderr, want string }{
		{"deno", "Check file:///w/x.ts\nerror: Uncaught Error: boom\n    at x.ts:1:7\n", "error: Uncaught Error: boom"},
		{"deno uncaught", "error: Uncaught (in promise) Error: boom\nthrow new Error(\"boom\");\n      ^\n    at math.ts:12:7\n", "error: Uncaught (in promise) Error: boom"},
		{"deno type error", "TS2322 [ERROR]: Type 'number' is not assignable to type 'string'.\nconst n: string = add(1, 2);\n      ^\n    at math.ts:8:7\n", "TS2322 [ERROR]: Type 'number' is not assignable to type 'string'."},
		{"node", "math.ts:12\nthrow new Error(\"boom\");\n      ^\n\nError: boom\n    at math.ts:12:7\n", "Error: boom"},
		{"tsc", "math.ts:8:7: error TS2322: Type 'number' is not assignable to type 'string'.\n", "math.ts:8:7: error TS2322: Type 'number' is not assignable to type 'string'."},
		{"empty", "\n", "exited with code 3"},
	} {
		if got := firstLine(tt.stderr, "exited with code %d", 3); got != tt.want {
			t.Errorf("%s: firstLine() = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestRenderJSON(t *testing.T) {
	p := plan.Build([]plan.Input{{Path: "/w/math.ts", Text: src}})
	results := []Result{
		{ID: "job1", Code: 1, Stdout: "hello\n" + plan.ResultMarker + `[{"line":0,"pass":true,"actual":"3"},{"line":1,"pass":false,"actual":"4"}]` + "\n"},
		{ID: "job2", Code: 0, Stdout: "2\n", DurationMs: 12},
	}
	out, err := Render(p, results, Meta{Title: "t", Root: "/w"}, Options{Format: FormatJSON})
	if err != nil {
		t.Fatal(err)
	}
	var got jsonReport
	if err := json.Unmarshal([]byte(out.Content), &got); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out.Content)
	}
	if got.Version != JSONVersion || got.Status != fail || got.Summary != out.Summary || len(got.Failures) != 1 {
		t.Errorf("header = %+v", got)
	}
	if len(got.Files) != 1 || got.Files[0].Path != "math.ts" || len(got.Files[0].Blocks) != 2 {
		t.Fatalf("files = %+v", got.Files)
	}
	test, ts := got.Files[0].Blocks[0], got.Files[0].Blocks[1]
	if test.Symbol != "add" || test.Lang != "test" || test.Line != 5 || test.Status != fail || test.Stdout != "hello\n" {
		t.Errorf("test block = %+v", test)
	}
	wantCases := []jsonCase{
		{Line: 5, Call: "add(1, 2)", Expected: "3", Actual: "3", Status: pass},
		{Line: 6, Call: "add(2, 2)", Expected: "5", Actual: "4", Status: fail},
	}
	if len(test.Cases) != 2 || test.Cases[0] != wantCases[0] || test.Cases[1] != wantCases[1] {
		t.Errorf("cases = %+v", test.Cases)
	}
	if ts.Lang != "ts" || ts.Line != 10 || ts.Status != pass || ts.Stdout != "2\n" || ts.DurationMs != 12 {
		t.Errorf("ts block = %+v", ts)
	}
	if _, err := Render(p, results, Meta{}, Options{Format: "xml"}); err == nil {
		t.Error("unknown format: no error")
	}
}

func TestSplitResultsAfterUnfinishedLine(t *testing.T) {
	stdout, results := splitResults("a\nprogress" + plan.ResultMarker + `[{"line":0,"pass":true}]` + "\nb\n")
	if stdout != "a\nprogressb\n" || len(results) != 1 || !results[0].Pass {
		t.Errorf("splitResults() = %q, %+v", stdout, results)
	}
}

func TestCaseErrorsCount(t *testing.T) {
	p := plan.Build([]plan.Input{{Path: "/w/f.ts", Text: "/**\n * ```test\n * (1 2): 3\n * (3 4): 5\n * ```\n */\nexport function f() {}\n"}})
	out, err := Render(p, nil, Meta{Root: "/w"}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if want := (Summary{Failed: 2, CasesFailed: 2}); out.Summary != want {
		t.Errorf("summary = %+v, want %+v", out.Summary, want)
	}
	// The cases that could not be parsed are counted as failed.
	if want := `<span class="lang">test</span> <span class="badge fail">2 failed</span><span class="time">`; !strings.Contains(out.Content, want) {
		t.Errorf("HTML lacks %q", want)
	}
}

func TestBadgeCountsOfCaseErrors(t *testing.T) {
	// A case that could not be parsed, next to one that passed.
	p := plan.Build([]plan.Input{{Path: "/w/f.ts", Text: "/**\n * ```test\n * (1, 2): 3\n * (3 4): 7\n * ```\n */\nexport function f(a: number, b: number) { return a + b; }\n"}})
	results := []Result{{ID: "job1", Code: 0, Stdout: plan.ResultMarker + `[{"line":0,"pass":true,"actual":"3"}]` + "\n"}}
	out, err := Render(p, results, Meta{Root: "/w"}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if want := `<span class="lang">test</span> <span class="badge fail">1 failed</span><span class="badge pass">1 passed</span>`; !strings.Contains(out.Content, want) {
		t.Errorf("HTML lacks %q", want)
	}
}

func TestLongCasesAreBrokenInHTMLOnly(t *testing.T) {
	const arg = `{ first: "aaaaaaaaaaaaaaaaaaaa", second: "bbbbbbbbbbbbbbbbbbbb" }`
	p := plan.Build([]plan.Input{{Path: "/w/f.ts", Text: "/**\n * ```test\n * (" + arg + "): " + arg + "\n * ```\n */\nexport function f(a: unknown) { return a; }\n"}})
	results := []Result{{ID: "job1", Stdout: plan.ResultMarker + `[{"line":0,"pass":true,"actual":"x"}]` + "\n"}}
	out, err := Render(p, results, Meta{Root: "/w"}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	const broken = "{\n  first: <span class=\"tok-string\">&#34;aaaaaaaaaaaaaaaaaaaa&#34;</span>,\n  second: <span class=\"tok-string\">&#34;bbbbbbbbbbbbbbbbbbbb&#34;</span>\n}"
	if want := `<td>f(` + broken + `)</td><td>` + broken + "</td>"; !strings.Contains(out.Content, want) {
		t.Errorf("HTML lacks %q", want)
	}
	out, err = Render(p, results, Meta{Root: "/w"}, Options{Format: FormatJSON})
	if err != nil {
		t.Fatal(err)
	}
	var got jsonReport
	if err := json.Unmarshal([]byte(out.Content), &got); err != nil {
		t.Fatal(err)
	}
	if c := got.Files[0].Blocks[0].Cases[0]; c.Call != "f("+arg+")" || c.Expected != arg {
		t.Errorf("JSON case = %+v", c)
	}
}

func TestRenderDiff(t *testing.T) {
	p := plan.Build([]plan.Input{{Path: "/w/math.ts", Text: src}})
	results := []Result{
		{ID: "job1", Code: 1, Stdout: plan.ResultMarker + `[{"line":0,"pass":true,"actual":"3"},{"line":1,"pass":false,"actual":"4"}]` + "\n"},
		{ID: "job2", Code: 0},
	}
	// Changes the second case, on line 6.
	const caseDiff = "--- a/math.ts\n+++ b/math.ts\n@@ -6 +6 @@\n- * (2, 2): 4\n+ * (2, 2): 5\n"

	out, err := Render(p, results, Meta{Root: "/w"}, Options{Diff: caseDiff})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		`<span class="badge changed">1 changed</span>`,
		`<li class="file changed has-fail has-changed">`,
		`<li class="sym item fail changed">`,
		`<article class="symbol item fail changed"`,
		`<div class="code fail changed">`,
		`<tr class="pass"><td`,
		`<tr class="fail changed"><td`,
		`<div class="code pass">`, // the ts block did not change
	} {
		if !strings.Contains(out.Content, s) {
			t.Errorf("HTML lacks %q", s)
		}
	}

	out, err = Render(p, results, Meta{Root: "/w"}, Options{Format: FormatJSON, Diff: caseDiff})
	if err != nil {
		t.Fatal(err)
	}
	var got jsonReport
	if err := json.Unmarshal([]byte(out.Content), &got); err != nil {
		t.Fatal(err)
	}
	f := got.Files[0]
	if !f.Changed || !f.Blocks[0].Changed || f.Blocks[1].Changed || f.Blocks[0].Cases[0].Changed || !f.Blocks[0].Cases[1].Changed {
		t.Errorf("JSON = %+v", f)
	}

	// Only the function body, on line 14, changes.
	out, err = Render(p, results, Meta{Root: "/w"}, Options{Diff: "+++ math.ts\n@@ -14 +14 @@\n-x\n+y\n"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Content, `<article class="symbol item fail changed"`) || strings.Contains(out.Content, `<div class="code fail changed">`) {
		t.Error("a change to the body does not mark only the declaration")
	}

	// The line of the ts block changes.
	out, err = Render(p, results, Meta{Root: "/w"}, Options{Diff: "+++ math.ts\n@@ -10 +10 @@\n-x\n+y\n"})
	if err != nil {
		t.Fatal(err)
	}
	if want := `<div class="lines"><pre class="gutter" aria-hidden="true"><span class="add">+</span></pre><pre><code>`; !strings.Contains(out.Content, want) {
		t.Errorf("HTML lacks %q", want)
	}

	// Lines removed from the code block.
	out, err = Render(p, results, Meta{Root: "/w"}, Options{Diff: "+++ math.ts\n@@ -10,2 +9,0 @@\n-a\n-b\n"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Content, `<div class="code pass changed">`) {
		t.Error("removing lines does not mark the block")
	}

	// The description, on line 2 below "/**", and the @param line.
	out, err = Render(p, results, Meta{Root: "/w"}, Options{Diff: "+++ math.ts\n@@ -2 +2 @@\n-x\n+y\n@@ -12 +12 @@\n-x\n+y\n"})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		"<div class=\"text changed\"><p>Adds <code>a</code>",
		`<dt class="changed">a</dt>`,
		`<article class="symbol item fail changed"`,
	} {
		if !strings.Contains(out.Content, s) {
			t.Errorf("HTML lacks %q", s)
		}
	}

	for _, d := range []string{"", "+++ other.ts\n@@ -6 +6 @@\n-x\n+y\n"} {
		out, err = Render(p, results, Meta{Root: "/w"}, Options{Diff: d})
		if err != nil {
			t.Fatal(err)
		}
		html := strings.Replace(out.Content, `<span class="badge changed">0 changed</span>`, "", 1)
		if strings.Contains(html, " changed\"") || strings.Contains(html, `class="lines"`) {
			t.Errorf("diff %q marks something", d)
		}
		if (d == "") == strings.Contains(out.Content, "0 changed") {
			t.Errorf("diff %q: wrong count", d)
		}
	}
}

func TestRenderFilters(t *testing.T) {
	const text = "/**\n * Module.\n * @module\n */\n\n" +
		"/**\n * ```test\n * (1): 1\n * ```\n */\nexport function a(x: number) { return x; }\n\n" +
		"/**\n * ```ts ignore\n * a(1);\n * ```\n */\nexport function b() {}\n\n" +
		"/** No examples. */\nexport function c() {}\n"
	p := plan.Build([]plan.Input{{Path: "/w/m.ts", Text: text}, {Path: "/w/n.ts", Text: "/** N. */\nexport const n = 1;\n"}})
	results := []Result{{ID: "job1", Code: 0, Stdout: plan.ResultMarker + `[{"line":0,"pass":true,"actual":"1"}]` + "\n"}}

	out, err := Render(p, results, Meta{Root: "/w"}, Options{Diff: "+++ m.ts\n@@ -8 +8 @@\n-x\n+y\n"})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		// Only the filters that show something, each radio button next to its label.
		`<div class="filters"><span>Show</span>` +
			`<input type="radio" name="filter" id="filter-all" class="filter" checked><label for="filter-all">all</label>` +
			`<input type="radio" name="filter" id="filter-changed" class="filter"><label for="filter-changed">changed</label>` +
			`<input type="radio" name="filter" id="filter-pass" class="filter"><label for="filter-pass">passed</label>` +
			`<input type="radio" name="filter" id="filter-ignored" class="filter"><label for="filter-ignored">ignored</label></div>`,
		`<section class="file has-changed has-pass has-ignored" id="`,
		`<section class="file" id="`, // n.ts: nothing to filter
		`<div class="doc module item">`,
		`<article class="symbol item pass changed" id="`,
		`<article class="symbol item ignored" id="`,
		`<article class="symbol item" id="`,
		`<li class="sym item pass changed">`,
	} {
		if !strings.Contains(out.Content, s) {
			t.Errorf("HTML lacks %q", s)
		}
	}
	if strings.Contains(out.Content, `id="filter-fail"`) {
		t.Error("HTML has the filter of failures without any")
	}

	// The summary counts an ignored block, but the declaration has passed.
	html := writePage(pageView{Summary: Summary{Passed: 1, Ignored: 1}, Files: []fileView{{Path: "p.ts", Symbols: []symbolView{{Name: "p", Status: pass}}}}})
	if strings.Contains(html, `id="filter-ignored"`) || !strings.Contains(html, `id="filter-pass"`) {
		t.Error("the filters do not follow the declarations")
	}

	// The error of a file is a failure of its own.
	html = writePage(pageView{Summary: Summary{Failed: 1}, Files: []fileView{{Path: "e.ts", Error: "boom", Status: fail}}})
	for _, s := range []string{`<label for="filter-fail">failed</label>`, `<section class="file has-fail" id="`, `<div class="error-box item fail">`} {
		if !strings.Contains(html, s) {
			t.Errorf("HTML lacks %q", s)
		}
	}
}

func TestModuleUsage(t *testing.T) {
	const decl = "export function add(a: number, b: number) { return a + b; }\n"
	p := plan.Build([]plan.Input{
		{Path: "/w/m.ts", Text: "/**\n * ```test\n * add(1, 2): 3\n * add(2, 2): 5\n * ```\n * @module\n */\n" + decl},
		{Path: "/w/plain.ts", Text: "/**\n * ```test ignore\n * add(1, 2): 3\n * ```\n * @module\n */\n" + decl},
	})
	results := []Result{{ID: "job1", Code: 1, Stdout: plan.ResultMarker + `[{"line":0,"pass":true,"actual":"3"},{"line":1,"pass":false,"actual":"4"}]` + "\n"}}
	out, err := Render(p, results, Meta{Root: "/w"}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if want := (Failure{File: "m.ts", Line: 3, Symbol: "(module)", Message: "add(2, 2): expected 5, got 4"}); len(out.Failures) != 1 || out.Failures[0] != want {
		t.Errorf("failures = %+v, want %+v", out.Failures, want)
	}
	for _, s := range []string{
		`<a href="#mod-m-ts-0">Module usage<span class="sr-only">, failed</span></a>`,
		`<div class="doc module item fail" id="mod-m-ts-0">` + "\n<h3>Module usage ",
		`<div class="doc module item ignored">`, // no test ran: no title
	} {
		if !strings.Contains(out.Content, s) {
			t.Errorf("HTML lacks %q", s)
		}
	}
}

func TestMarkdownFile(t *testing.T) {
	p := plan.Build([]plan.Input{
		{Path: "/w/README.md", Text: "# Title\n\nSee [JSR][jsr].\n\n```ts pretest\nimport { f } from \"./f.ts\";\n```\n\n```test\nf(1): 2\n```\n\n[jsr]: https://jsr.io\n"},
		{Path: "/w/other.md", Text: "[JSR][jsr]\n"},
	})
	results := []Result{{ID: "job1", Code: 1, Stdout: plan.ResultMarker + `[{"line":0,"pass":false,"actual":"3"}]` + "\n"}}
	out, err := Render(p, results, Meta{Root: "/w"}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if want := (Failure{File: "README.md", Line: 10, Symbol: "(document)", Message: "f(1): expected 2, got 3"}); len(out.Failures) != 1 || out.Failures[0] != want {
		t.Errorf("failures = %+v, want %+v", out.Failures, want)
	}
	for _, s := range []string{
		">Title</h1>",
		`See <a href="https://jsr.io">JSR</a>.`, // defined after the code blocks
		"<p>[JSR][jsr]</p>",                     // not defined in this file
	} {
		if !strings.Contains(out.Content, s) {
			t.Errorf("HTML lacks %q", s)
		}
	}
	if strings.Contains(out.Content, usageTitle) {
		t.Error("a Markdown file is titled as a module")
	}
}

func TestExamplesInNavigation(t *testing.T) {
	const text = "/**\n * @example Of the module\n * ```ts\n * f(1);\n * ```\n * @module\n */\n\n" +
		"/**\n * F.\n *\n * @example Edges of `f` & [more](https://example.com)\n * ```test\n * (1): 1\n * ```\n" +
		" * @example\n * ```test\n * (2): 2\n * ```\n" +
		" * @example Wrong\n * ```test\n * (3): 4\n * ```\n" +
		" * @example Only text\n */\nexport function f(x: number) { return x; }\n"
	p := plan.Build([]plan.Input{{Path: "/w/m.ts", Text: text}})
	result := func(id, pass, actual string) Result {
		return Result{ID: id, Stdout: plan.ResultMarker + `[{"line":0,"pass":` + pass + `,"actual":"` + actual + `"}]` + "\n"}
	}
	results := []Result{{ID: "job1"}, result("job2", "true", "1"), result("job3", "true", "2"), result("job4", "false", "3")}
	// Changes the case of "Wrong", on line 22.
	out, err := Render(p, results, Meta{Root: "/w"}, Options{Diff: "+++ m.ts\n@@ -22 +22 @@\n-x\n+y\n"})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		// No test block of the module ran, so that it has no title of its own.
		`<li class="sym item pass">` + "\n" + `<ul class="examples">` + "\n" +
			`<li><span class="dot pass" title="passed"></span><a href="#ex-mod-m-ts-0-0">Of the module<span class="sr-only">, passed</span></a></li>` + "\n</ul></li>\n",
		// The example without a title is left out, and a link has no links in it.
		`<a href="#sym-f-0">f<span class="sr-only">, failed</span></a>` + "\n" + `<ul class="examples">` + "\n" +
			`<li><span class="dot pass" title="passed"></span><a href="#ex-sym-f-0-0">Edges of <code>f</code> &amp; more<span class="sr-only">, passed</span></a></li>` + "\n" +
			`<li class="changed"><span class="dot fail" title="failed"></span><a href="#ex-sym-f-0-2">Wrong<span class="sr-only">, failed</span></a></li>` + "\n" +
			`<li><span class="dot " title=""></span><a href="#ex-sym-f-0-3">Only text</a></li>` + "\n</ul></li>\n",
		`<div class="example-title" id="ex-mod-m-ts-0-0">Of the module</div>`,
		`<div class="example-title" id="ex-sym-f-0-0">`,
		`<div class="example-title" id="ex-sym-f-0-2">Wrong</div>`,
	} {
		if !strings.Contains(out.Content, s) {
			t.Errorf("HTML lacks %q", s)
		}
	}
	if n := strings.Count(out.Content, `<ul class="examples">`); n != 2 {
		t.Errorf("%d lists of examples, want 2", n)
	}

	// Changes the example of the module, on line 4. The filter of changes
	// hides the items without the class.
	out, err = Render(p, results, Meta{Root: "/w"}, Options{Diff: "+++ m.ts\n@@ -4 +4 @@\n-x\n+y\n"})
	if err != nil {
		t.Fatal(err)
	}
	if want := `<li class="sym item pass changed">` + "\n" + `<ul class="examples">` + "\n" + `<li class="changed">`; !strings.Contains(out.Content, want) {
		t.Errorf("HTML lacks %q", want)
	}
}

func TestHeadingsInNavigation(t *testing.T) {
	const text = "# The `f` [guide](https://example.com)\n\nIntro\n\n" + // line 1
		"## Right\n\n```test\nf(1): 1\n```\n\n### Detail\n\n" + // line 5
		"Wrong & more\n---\n\n```test\nf(2): 3\n```\n\n" + // line 13
		"> ## Quoted\n\n## Text only\n\n```ts pretest\nconst f = (n: number) => n;\n```\n"
	p := plan.Build([]plan.Input{
		{Path: "/w/a.md", Text: text},
		{Path: "/w/m.ts", Text: "/**\n * ## Heading\n * @module\n */\nexport const x = 1;\n"},
	})
	results := []Result{
		{ID: "job1", Stdout: plan.ResultMarker + `[{"line":0,"pass":true,"actual":"1"}]` + "\n"},
		{ID: "job2", Stdout: plan.ResultMarker + `[{"line":0,"pass":false,"actual":"2"}]` + "\n"},
	}
	// Changes the case on line 17.
	out, err := Render(p, results, Meta{Root: "/w"}, Options{Diff: "+++ a.md\n@@ -17 +17 @@\n-x\n+y\n"})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		`<li class="sym item fail changed">` + "\n" + `<ul class="examples">` + "\n" +
			// The section of the title has all the others in it.
			`<li class="h1 changed"><span class="dot fail" title="failed"></span><a href="#h-0-0">The <code>f</code> guide<span class="sr-only">, failed</span></a></li>` + "\n" +
			`<li class="h2"><span class="dot pass" title="passed"></span><a href="#h-0-1">Right<span class="sr-only">, passed</span></a></li>` + "\n" +
			`<li class="h2 changed"><span class="dot fail" title="failed"></span><a href="#h-0-2">Wrong &amp; more<span class="sr-only">, failed</span></a></li>` + "\n" +
			`<li class="h2"><span class="dot " title=""></span><a href="#h-0-3">Text only</a></li>` + "\n</ul></li>\n",
		`<h1 id="h-0-0">The <code>f</code> <a href="https://example.com">guide</a></h1>`,
		`<h2 id="h-0-2">Wrong &amp; more</h2>`,
		"<h3>Detail</h3>",
		"<h2>Quoted</h2>",
		"<h2>Heading</h2>", // of a module comment
	} {
		if !strings.Contains(out.Content, s) {
			t.Errorf("HTML lacks %q", s)
		}
	}
}

func TestHeadingSections(t *testing.T) {
	const text = "## A\n\n```ts\n1;\n```\n\n" + // line 1
		"- b\n\n  ```ts\n  2;\n  ```\n\n  ## In a list\n\n```ts\n3;\n```\n\n" + // line 7
		"## ![Set & up](a.svg)\n\n```ts\n4;\n```\n\n" + // line 19
		"## ![](b.svg)\n\n```ts\n5;\n```\n\n" + // line 25
		"## C\n" // line 31
	p := plan.Build([]plan.Input{{Path: "/w/a.md", Text: text}})
	// The third block, after the list, and the one below no title fail.
	results := []Result{{ID: "job1"}, {ID: "job2"}, {ID: "job3", Code: 1}, {ID: "job4"}, {ID: "job5", Code: 1}}
	index := func(diff string) (string, string) {
		out, err := Render(p, results, Meta{Root: "/w"}, Options{Diff: diff})
		if err != nil {
			t.Fatal(err)
		}
		_, nav, _ := strings.Cut(out.Content, "<nav>")
		nav, _, _ = strings.Cut(nav, "</nav>")
		return nav, out.Content
	}

	nav, _ := index("")
	for _, s := range []string{
		`<a href="#h-0-0">A<span class="sr-only">, failed</span></a>`,
		`<a href="#h-0-1">Set &amp; up<span class="sr-only">, passed</span></a>`,
		`<a href="#h-0-3">C</a>`,
	} {
		if !strings.Contains(nav, s) {
			t.Errorf("index lacks %q:\n%s", s, nav)
		}
	}
	if n := strings.Count(nav, `<li class="h2">`); n != 3 {
		t.Errorf("%d headings, want 3:\n%s", n, nav)
	}

	for _, tt := range []struct {
		name, diff string
		want       []string // the anchors of the changed headings
	}{
		{"removed before a heading", "@@ -19,2 +18,0 @@\n-x\n-\n", []string{"h-0-0"}},
		{"replaced heading", "@@ -19 +19 @@\n-## B\n+## X\n", []string{"h-0-1"}},
		{"blank line in no block", "@@ -17,0 +18 @@\n+\n", []string{"h-0-0"}},
		{"removed at the end", "@@ -32 +31,0 @@\n-x\n", []string{"h-0-3"}},
	} {
		nav, content := index("+++ a.md\n" + tt.diff)
		var got []string
		for _, l := range strings.Split(nav, "\n") {
			if strings.HasPrefix(l, `<li class="h2 changed">`) {
				_, id, _ := strings.Cut(l, `href="#`)
				id, _, _ = strings.Cut(id, `"`)
				got = append(got, id)
			}
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: changed = %v, want %v", tt.name, got, tt.want)
		}
		// The filter of changes must not hide the document of such a heading.
		if !strings.Contains(content, `<div class="doc module item fail changed">`) || !strings.Contains(content, `<span class="badge changed">1 changed</span>`) {
			t.Errorf("%s: the document is not marked", tt.name)
		}
	}
}

func TestBadgeCounts(t *testing.T) {
	ok := "/**\n * ```test\n * (1, 2): 3\n * (2, 2): 4\n * (3, 2): 5\n * ```\n */\nexport function add(a: number, b: number) { return a + b; }\n"
	p := plan.Build([]plan.Input{{Path: "/w/math.ts", Text: src}, {Path: "/w/ok.ts", Text: ok}})
	results := []Result{
		{ID: "job1", Code: 1, Stdout: plan.ResultMarker + `[{"line":0,"pass":true,"actual":"3"},{"line":1,"pass":false,"actual":"4"}]` + "\n"},
		{ID: "job2", Code: 0},
		{ID: "job3", Code: 0, Stdout: plan.ResultMarker + `[{"line":0,"pass":true,"actual":"3"},{"line":1,"pass":true,"actual":"4"},{"line":2,"pass":true,"actual":"5"}]` + "\n"},
	}
	out, err := Render(p, results, Meta{Root: "/w"}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		// A file and a declaration count their tests, the failed first: each
		// case of a test block, and each snippet.
		"<h2>math.ts " + `<span class="badge fail">1 failed</span><span class="badge pass">2 passed</span></h2>`,
		`<span class="badge kind">function</span> <span class="badge fail">1 failed</span><span class="badge pass">2 passed</span>`,
		"<h2>ok.ts " + `<span class="badge pass">3 passed</span></h2>`,
		// A test block counts its cases.
		`<span class="lang">test</span> <span class="badge fail">1 failed</span><span class="badge pass">1 passed</span>`,
		`<span class="lang">test</span> <span class="badge pass">3 passed</span>`,
		// A snippet is one example.
		`<span class="lang">ts</span> <span class="badge pass">passed</span>`,
	} {
		if !strings.Contains(out.Content, s) {
			t.Errorf("HTML lacks %q", s)
		}
	}
}

func TestBadgeCountsOfTypeError(t *testing.T) {
	// Every case passed at run time, but type checking failed: no case to
	// count as failed, and the block is one failed test.
	p := plan.Build([]plan.Input{{Path: "/w/ok.ts", Text: "/**\n * ```test\n * (1, 2): 3\n * (2, 2): 4\n * ```\n */\nexport function add(a: number, b: number) { return a + b; }\n"}})
	results := []Result{{ID: "job1", Code: 1, Stderr: "TS2322 [ERROR]: no\n", Stdout: plan.ResultMarker + `[{"line":0,"pass":true,"actual":"3"},{"line":1,"pass":true,"actual":"4"}]` + "\n"}}
	out, err := Render(p, results, Meta{Root: "/w"}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if want := (Summary{Failed: 1, CasesPassed: 2}); out.Summary != want {
		t.Errorf("summary = %+v, want %+v", out.Summary, want)
	}
	for _, s := range []string{
		"<h2>ok.ts " + `<span class="badge fail">1 failed</span></h2>`,
		`<span class="lang">test</span> <span class="badge fail">failed</span>`,
	} {
		if !strings.Contains(out.Content, s) {
			t.Errorf("HTML lacks %q", s)
		}
	}
}

func TestCountsOfBlocksThatDidNotRun(t *testing.T) {
	// Every case of a test block that could not run has failed.
	cases := "/**\n * ```test\n * (1, 2): 3\n * (2, 2): 4\n * (3 4): 7\n * ```\n */\n"
	for _, tt := range []struct {
		name, text string
		results    []Result
	}{
		// The comment is not on a function, so the block has no target.
		{"no target", cases + "export const x = 1;\n", nil},
		{"not run", cases + "export function add(a: number, b: number) { return a + b; }\n", nil},
		{"crashed", cases + "export function add(a: number, b: number) { return a + b; }\n", []Result{{ID: "job1", Code: 1, Stderr: "error: boom\n"}}},
	} {
		p := plan.Build([]plan.Input{{Path: "/w/m.ts", Text: tt.text}})
		out, err := Render(p, tt.results, Meta{Root: "/w"}, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if out.Summary.Failed != 3 || out.Summary.Passed != 0 {
			t.Errorf("%s: summary = %+v, want 3 failed", tt.name, out.Summary)
		}
		if want := "<h2>m.ts " + `<span class="badge fail">3 failed</span></h2>`; !strings.Contains(out.Content, want) {
			t.Errorf("%s: HTML lacks %q", tt.name, want)
		}
	}
}

const coverageSrc = `/**
 * Halves even numbers.
 *
 * ` + "```test\n * (4): 2\n * ```" + `
 */
export function half(n: number): number {
  if (n % 2 !== 0) {
    throw new Error("odd");
  }
  return n / 2;
}

/** A shape. */
export interface Shape {
  sides: number;
}
`

func TestCoverage(t *testing.T) {
	p := plan.Build([]plan.Input{{Path: "/w/half.ts", Text: coverageSrc}, {Path: "/w/notes.md", Text: "# Notes\n"}})
	results := []Result{{ID: "job1", Stdout: plan.ResultMarker + `[{"line":0,"pass":true,"actual":"2"}]` + "\n"}}
	// Deno's lcov of the run, with a file that is not documented.
	lcov := "SF:/w/half.ts\nDA:8,1\nDA:9,1\nDA:10,0\nDA:11,1\nDA:12,1\nDA:13,1\nend_of_record\n" +
		"SF:/w/other.ts\nDA:1,0\nend_of_record\n"
	opts := Options{Coverage: &coverage.Input{LCOV: lcov}}
	out, err := Render(p, results, Meta{Root: "/w"}, opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<span class="badge coverage">coverage: 83% of lines (5/6)</span>`,
		`<span class="badge coverage" title="5 of 6 lines ran; not run: 10">83% lines</span>`,
		`<p class="not-run">Not run by the examples: line 10</p>`,
	} {
		if !strings.Contains(out.Content, want) {
			t.Errorf("missing %s", want)
		}
	}
	// One badge for the file and one for half; none for Shape or notes.md.
	if n := strings.Count(out.Content, `83% lines</span>`); n != 2 {
		t.Errorf("%d coverage badges of 83%%, want 2", n)
	}
	if n := strings.Count(out.Content, `class="badge coverage" title=`); n != 2 {
		t.Errorf("%d coverage badges, want 2", n)
	}

	opts.Format = FormatJSON
	out, err = Render(p, results, Meta{Root: "/w"}, opts)
	if err != nil {
		t.Fatal(err)
	}
	var rep struct {
		Coverage *coverage.Stats `json:"coverage"`
		Files    []struct {
			Path     string          `json:"path"`
			Coverage *coverage.Stats `json:"coverage"`
		} `json:"files"`
	}
	if err := json.Unmarshal([]byte(out.Content), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Coverage == nil || rep.Coverage.Lines != 6 || rep.Coverage.Covered != 5 || rep.Coverage.NotRun != nil {
		t.Errorf("coverage = %+v", rep.Coverage)
	}
	if len(rep.Files) != 2 || rep.Files[0].Coverage == nil || !slices.Equal(rep.Files[0].Coverage.NotRun, []int{10}) || rep.Files[1].Coverage != nil {
		t.Errorf("files = %+v", rep.Files)
	}
}

func TestCoverageOfNoFile(t *testing.T) {
	p := plan.Build([]plan.Input{{Path: "/w/half.ts", Text: coverageSrc}})
	out, err := Render(p, nil, Meta{Root: "/w"}, Options{Coverage: &coverage.Input{}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Content, `coverage: no file ran`) || strings.Contains(out.Content, `% lines`) {
		t.Errorf("coverage of no file is not shown as such")
	}
	out, err = Render(p, nil, Meta{Root: "/w"}, Options{Format: FormatJSON})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.Content, `"coverage"`) {
		t.Errorf("JSON has coverage although it was not measured")
	}
}
