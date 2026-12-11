package report

import (
	"encoding/json"
	"strings"
	"testing"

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
	want := Summary{Passed: 1, Failed: 1, CasesPassed: 1, CasesFailed: 1}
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
	if want := (Summary{Failed: 1, CasesFailed: 2}); out.Summary != want {
		t.Errorf("summary = %+v, want %+v", out.Summary, want)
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
	if want := `<td class="fits">f(` + broken + `)</td><td class="fits">` + broken + "</td>"; !strings.Contains(out.Content, want) {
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

func TestCellsWrapOnlyLongLines(t *testing.T) {
	long := `"` + strings.Repeat("a", 50) + `"`
	for _, tt := range []struct{ in, want string }{
		{"f(1)", `<td class="fits">`},
		{"[" + long + ", 1]", `<td class="broken">`},
		{long, "<td>"},
	} {
		w := &writer{}
		w.expression(tt.in)
		if !strings.HasPrefix(w.String(), tt.want) {
			t.Errorf("%s: got %s, want %s", tt.in, w.String(), tt.want)
		}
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
		`<li class="file changed">`,
		`<li class="sym changed">`,
		`<article class="symbol fail changed"`,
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
	if !strings.Contains(out.Content, `<article class="symbol fail changed"`) || strings.Contains(out.Content, `<div class="code fail changed">`) {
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
		`<article class="symbol fail changed"`,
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
