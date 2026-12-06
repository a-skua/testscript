package report

import (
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
	out, err := Render(p, results, Meta{Title: "t", Root: "/w"})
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
		if !strings.Contains(out.HTML, s) {
			t.Errorf("HTML lacks %q", s)
		}
	}
	if strings.Contains(out.HTML, "testscript:result") {
		t.Error("HTML contains the result marker")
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
