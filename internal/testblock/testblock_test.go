package testblock

import (
	"testing"
)

func TestParse(t *testing.T) {
	cases, errs := Parse(`(1, 2): 3
// a comment

("a)", [1, (2)]): { x: "):" }
(): undefined
(-1): throws
1, 2: 3
(1, 2) 3
(1, 2):
((1): 2`)

	want := []Case{
		{Line: 0, Source: "(1, 2): 3", Args: "1, 2", Expected: "3"},
		{Line: 3, Source: `("a)", [1, (2)]): { x: "):" }`, Args: `"a)", [1, (2)]`, Expected: `{ x: "):" }`},
		{Line: 4, Source: "(): undefined", Args: "", Expected: "undefined"},
		{Line: 5, Source: "(-1): throws", Args: "-1", Expected: "throws", Throws: true},
	}
	if len(cases) != len(want) {
		t.Fatalf("cases = %#v", cases)
	}
	for i := range want {
		if cases[i] != want[i] {
			t.Errorf("case %d = %#v, want %#v", i, cases[i], want[i])
		}
	}
	wantErrLines := []int{1, 6, 7, 8, 9}
	if len(errs) != len(wantErrLines) {
		t.Fatalf("errs = %#v", errs)
	}
	for i, l := range wantErrLines {
		if errs[i].Line != l {
			t.Errorf("err %d line = %d, want %d (%v)", i, errs[i].Line, l, errs[i])
		}
	}
}

func TestParseArguments(t *testing.T) {
	for _, tt := range []struct{ line, args, expected string }{
		{`(/[)]/): true`, `/[)]/`, `true`},
		{`(/\(/g, 4 / 2): "/"`, `/\(/g, 4 / 2`, `"/"`},
		{`(1 /* ): */): 1`, `1 /* ): */`, `1`},
		{"(`${f(\"`\")})`): 1", "`${f(\"`\")})`", `1`},
		{`((a: number): number => a): 1`, `(a: number): number => a`, `1`},
		{`(x ? (a) : b): (c)`, `x ? (a) : b`, `(c)`},
	} {
		cases, errs := Parse(tt.line)
		if len(errs) != 0 || len(cases) != 1 || cases[0].Args != tt.args || cases[0].Expected != tt.expected {
			t.Errorf("Parse(%q) = %+v, %v", tt.line, cases, errs)
		}
	}
	for _, line := range []string{`(1)(2): 3`, `(1), g(2): 3`, `(1); g(2): 3`, `(/[)/): 1`} {
		if cases, errs := Parse(line); len(errs) != 1 {
			t.Errorf("Parse(%q) = %+v, %v, want an error", line, cases, errs)
		}
	}
}

func TestParseNamed(t *testing.T) {
	for _, tt := range []struct{ line, name, args, expected string }{
		{`add(1, 2): 3`, "add", "1, 2", "3"},
		{`Point.origin(): { x: 0 }`, "Point.origin", "", "{ x: 0 }"},
		{`a.b.delete(")"): throws`, "a.b.delete", `")"`, "throws"},
		{`$_1(f(1)): g(2)`, "$_1", "f(1)", "g(2)"},
		{`足す(1): 2`, "足す", "1", "2"},
		{`(add(1, 2)): 3`, "", "add(1, 2)", "3"},
	} {
		cases, errs := Parse(tt.line)
		if len(errs) != 0 || len(cases) != 1 {
			t.Errorf("Parse(%q) = %+v, %v", tt.line, cases, errs)
			continue
		}
		c := cases[0]
		if c.Name != tt.name || c.Args != tt.args || c.Expected != tt.expected || c.Source != tt.line || c.Throws != (tt.expected == "throws") {
			t.Errorf("Parse(%q) = %+v", tt.line, c)
		}
	}
	for _, line := range []string{
		`new Point(1): 1`, `await f(1): 1`, `a["b"](1): 1`, `a?.b(1): 1`, `.a(1): 1`, `a.(1): 1`, `a..b(1): 1`,
		`1a(1): 1`, `#a(1): 1`, `f<number>(1): 1`, `f (1): 1`, `f(1)(2): 3`, `f(1).g(2): 3`, `f: 1`,
	} {
		if cases, errs := Parse(line); len(errs) != 1 {
			t.Errorf("Parse(%q) = %+v, %v, want an error", line, cases, errs)
		}
	}
}

func TestParseComments(t *testing.T) {
	cases, errs := Parse("  // why\n(1): 2\n(1): 2 // a comment of the expected value")
	if len(cases) != 2 || len(errs) != 1 || errs[0].Line != 0 || errs[0].Source != "// why" || errs[0].Message != commentError {
		t.Errorf("Parse() = %+v, %+v", cases, errs)
	}
}
