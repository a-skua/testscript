package coverage

import (
	"maps"
	"reflect"
	"testing"
)

const lib = `/** Adds. */
export function add(a: number, b: number): number {
  const x: number = a + b;
  return x;
}

interface Foo {
  bar: string;
}

export function unused(f: Foo): string {
  if (f.bar === "") {
    return "empty";
  }
  return f.bar;
}
`

// What Node.js 22.24 recorded for lib above when a program called add(1, 2).
var libRun = []Range{{0, 285, 1}, {20, 105, 1}, {148, 245, 0}}

func TestFromV8(t *testing.T) {
	got, err := FromV8(V8File{Path: "/w/lib.ts", Text: lib, Runs: [][]Range{libRun}})
	if err != nil {
		t.Fatal(err)
	}
	// The interface has no code; a function that was not called counts as not
	// run on the line of its declaration too.
	want := Lines{2: 1, 3: 1, 4: 1, 11: 0, 12: 0, 13: 0, 15: 0}
	if !maps.Equal(got, want) {
		t.Errorf("lines = %v, want %v", got, want)
	}
}

func TestFromV8AddsRuns(t *testing.T) {
	// What Node.js recorded when a second program called unused({ bar: "" })
	// and unused({ bar: "x" }): the block of the if and the rest of the
	// function ran once.
	called := []Range{{0, 285, 1}, {20, 105, 0}, {148, 245, 2}, {202, 244, 1}}
	got, err := FromV8(V8File{Path: "/w/lib.ts", Text: lib, Runs: [][]Range{libRun, called}})
	if err != nil {
		t.Fatal(err)
	}
	want := Lines{2: 1, 3: 1, 4: 1, 11: 2, 12: 2, 13: 1, 15: 1}
	if !maps.Equal(got, want) {
		t.Errorf("lines = %v, want %v", got, want)
	}
}

func TestFromV8WithoutRuns(t *testing.T) {
	got, err := FromV8(V8File{Path: "/w/lib.ts", Text: lib})
	if err != nil {
		t.Fatal(err)
	}
	if s := got.Between(1, 0); s.Lines != 7 || s.Covered != 0 {
		t.Errorf("stats = %+v", s)
	}
}

func TestFromV8LeavesOutTypes(t *testing.T) {
	text := `import type { A } from "./a.ts";
import { b } from "./b.ts";
export type { A };
import type Fs = require("node:fs");
declare const c: number;
export function f(x: string): string;
export function f(x: number): number;
export function f(x: unknown) {
  return x;
}
abstract class K {
  abstract m(): void;
  abstract r: number;
  declare p: string;
  q = 1;
  s: number;
  constructor() {
    b();
  }
}
`
	got, err := FromV8(V8File{Path: "/w/t.ts", Text: text})
	if err != nil {
		t.Fatal(err)
	}
	want := Lines{2: 0, 8: 0, 9: 0, 11: 0, 15: 0, 16: 0, 17: 0, 18: 0}
	if !maps.Equal(got, want) {
		t.Errorf("lines = %v, want %v", got, want)
	}
}

const functions = `export const one = () => 1;
export const two = () =>
  2;
export const three = (x: number) => {
  return x * 3;
};
export class C {
  x: number;
  y = 1;
  constructor() {
    this.x = 0;
  }
}
export class D {
  z: number;
}
`

func TestFromV8CountsFunctionsAndFields(t *testing.T) {
	// What Node.js 22.24 recorded for functions above when a program called
	// one() and new C().
	run := []Range{{0, 265, 1}, {19, 26, 1}, {47, 56, 0}, {79, 113, 0}, {130, 193, 1}, {156, 191, 1}, {209, 225, 0}}
	got, err := FromV8(V8File{Path: "/w/f.ts", Text: functions, Runs: [][]Range{run}})
	if err != nil {
		t.Fatal(err)
	}
	// Functions that were not called have not run, on the line of their
	// declaration too, and neither have the fields of a class without
	// instances.
	want := Lines{1: 1, 2: 0, 3: 0, 4: 0, 5: 0, 7: 1, 8: 1, 9: 1, 10: 1, 11: 1, 14: 1, 15: 0}
	if !maps.Equal(got, want) {
		t.Errorf("lines = %v, want %v", got, want)
	}
}

func TestFromV8CountsUTF16(t *testing.T) {
	// "😀" is 4 bytes and 2 UTF-16 units: V8's offset of "return" is 40, its
	// byte offset 42.
	text := "const s = \"😀\";\nexport function f() {\n  return s;\n}\n"
	got, err := FromV8(V8File{Path: "/w/u.ts", Text: text, Runs: [][]Range{{{0, 52, 1}, {23, 51, 0}, {40, 41, 5}}}})
	if err != nil {
		t.Fatal(err)
	}
	want := Lines{1: 1, 2: 0, 3: 5}
	if !maps.Equal(got, want) {
		t.Errorf("lines = %v, want %v", got, want)
	}
}

func TestParseLCOV(t *testing.T) {
	text := "SF:/w/lib.ts\nFN:2,add\nDA:2,1\nDA:3,1\nDA:11,0\nLH:2\nLF:3\nend_of_record\n" +
		"SF:/w/b.ts\nDA:1,0\nend_of_record\nSF:/w/lib.ts\nDA:11,2\nDA:12,1,abc\nend_of_record\n"
	got := ParseLCOV(text)
	want := map[string]Lines{
		"/w/lib.ts": {2: 1, 3: 1, 11: 2, 12: 1},
		"/w/b.ts":   {1: 0},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lcov = %v, want %v", got, want)
	}
}

func TestBetween(t *testing.T) {
	l := Lines{2: 1, 3: 0, 4: 0, 6: 2, 9: 0}
	got := l.Between(3, 6)
	want := Stats{Lines: 3, Covered: 1, NotRun: []int{3, 4}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("stats = %+v, want %+v", got, want)
	}
	if p := l.Between(1, 0).Percent(); p != 40 {
		t.Errorf("percent = %d, want 40", p)
	}
	if p := (Stats{Lines: 3, Covered: 2}).Percent(); p != 66 {
		t.Errorf("percent = %d, want 66 (rounded down)", p)
	}
}

func TestSpans(t *testing.T) {
	for _, c := range []struct {
		lines []int
		want  string
	}{
		{nil, ""},
		{[]int{3}, "3"},
		{[]int{3, 5, 6, 7, 9, 10}, "3, 5–7, 9–10"},
	} {
		if got := Spans(c.lines); got != c.want {
			t.Errorf("Spans(%v) = %q, want %q", c.lines, got, c.want)
		}
	}
}
