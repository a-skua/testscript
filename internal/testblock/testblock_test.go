package testblock

import "testing"

// The syntax in detail is specified and tested in docs/TEST_BLOCK.md. Its tables
// are read by Parse itself, so these tests make sure that no line gets lost.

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

func TestParseComments(t *testing.T) {
	cases, errs := Parse("  // why\n(1): 2\n(1): 2 // a comment of the expected value")
	if len(cases) != 2 || len(errs) != 1 || errs[0].Line != 0 || errs[0].Source != "// why" || errs[0].Message != commentError {
		t.Errorf("Parse() = %+v, %+v", cases, errs)
	}
}
