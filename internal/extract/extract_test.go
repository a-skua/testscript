package extract

import (
	"reflect"
	"testing"
)

const src = `/**
 * Math helpers.
 * @module
 */

/** Adds. */
export function add(a: number, b: number): number {
  return a + b;
}

/** Not exported. */
function hidden() {}

/** Doubles. */
export const double = (n: number): number => n * 2;

export const { x, y: [z] } = { x: 1, y: [2] };

/** A point. */
export class Point<T extends { n: number }> {
  /** The origin. */
  static origin(): Point<{ n: number }> { return new Point(); }
  /** Norm. */
  norm(): number { return 0; }
  /** Label. */
  label = "p";
}

/** Shape. */
export interface Shape { area(): number }
export type Id = string;
type Local = number;
const local = 1;
export { local as renamed, type Local };
export * as ns from "./other.ts";
/** Default. */
export default function main() {}
`

func TestParse(t *testing.T) {
	m, err := Parse("/x/math.ts", src)
	if err != nil {
		t.Fatal(err)
	}
	if m.Doc == nil || m.Doc.Description.Blocks[0].Text != "Math helpers." {
		t.Fatalf("module doc = %#v", m.Doc)
	}
	if !m.HasDefault {
		t.Error("HasDefault = false")
	}

	type sym struct{ Name, Kind, Call string }
	var got []sym
	for _, s := range m.Symbols {
		got = append(got, sym{s.Name, s.Kind, s.Call})
	}
	want := []sym{
		{"add", "function", "add"},
		{"hidden", "function", ""},
		{"double", "function", "double"},
		{"Point", "class", ""},
		{"Point.origin", "method", "Point.origin"},
		{"Point#norm", "method", ""},
		{"Point#label", "property", ""},
		{"Shape", "interface", ""},
		{"main", "function", DefaultImportName},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("symbols =\n%v\nwant\n%v", got, want)
	}

	sigs := map[string]string{}
	for _, s := range m.Symbols {
		sigs[s.Name] = s.Signature
	}
	for name, want := range map[string]string{
		"add":          "export function add(a: number, b: number): number",
		"double":       "const double = (n: number): number =>",
		"Point":        "export class Point<T extends { n: number }>",
		"Point.origin": "static origin(): Point<{ n: number }>",
		"Point#label":  `label = "p"`,
	} {
		if sigs[name] != want {
			t.Errorf("signature of %s = %q, want %q", name, sigs[name], want)
		}
	}
	ends := map[string][3]int{}
	for _, s := range m.Symbols {
		ends[s.Name] = [3]int{s.DocLine, s.Line, s.EndLine}
	}
	for name, want := range map[string][3]int{
		"add":          {6, 7, 9},
		"double":       {14, 15, 15},
		"Point":        {19, 20, 27},
		"Point.origin": {21, 22, 22},
	} {
		if ends[name] != want {
			t.Errorf("lines of %s (doc, declaration, end) = %v, want %v", name, ends[name], want)
		}
	}

	wantExports := []Export{
		{Name: "Id", Type: true},
		{Name: "Local", Type: true},
		{Name: "Point"},
		{Name: "Shape", Type: true},
		{Name: "add"},
		{Name: "double"},
		{Name: "ns"},
		{Name: "renamed"},
		{Name: "x"},
		{Name: "z"},
	}
	if !reflect.DeepEqual(m.Exports, wantExports) {
		t.Errorf("exports =\n%v\nwant\n%v", m.Exports, wantExports)
	}
}

func TestDeclaredNames(t *testing.T) {
	names, err := DeclaredNames("/x/snippet.ts", `
import def, { a, b as c } from "./m.ts";
import * as ns from "./n.ts";
const { d, e: [f] } = obj;
function g() {}
class H {}
type I = 1;
console.log(a);
`)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"def": true, "a": true, "c": true, "ns": true, "d": true, "f": true, "g": true, "H": true, "I": true}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("names = %v, want %v", names, want)
	}
}

func TestSameLineMemberDoc(t *testing.T) {
	m, err := Parse("/x/a.ts", "export class C { /** m */ static m() { return 1; } }\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Symbols) != 1 || m.Symbols[0].Name != "C.m" || m.Symbols[0].Call != "C.m" {
		t.Errorf("symbols = %#v", m.Symbols)
	}
}

func TestSeparateExports(t *testing.T) {
	m, err := Parse("/w/m.ts", `export { before, C };
/** d */
function before() {}
/** d */
function renamed() {}
/** d */
const arrow = () => 1;
/** d */
class C { /** d */ static make() {} }
/** d */
function def() {}
/** d */
function typeOnly() {}
/** d */
function hidden() {}
/** d */
function other() {}
interface Options {}
interface Both {}
const Both = 1;
export { renamed as alias, arrow, Options, Both };
export type { typeOnly };
export { other } from "./other.ts";
export default def;
`)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct {
		call     string
		exported bool
	}{
		"before":   {"before", true},
		"renamed":  {"alias", true},
		"arrow":    {"arrow", true},
		"C":        {"", true},
		"C.make":   {"C.make", true},
		"def":      {DefaultImportName, true},
		"typeOnly": {"", true},
		"hidden":   {"", false},
		"other":    {"", false},
	}
	if len(m.Symbols) != len(want) {
		t.Errorf("got %d symbols, want %d", len(m.Symbols), len(want))
	}
	for _, s := range m.Symbols {
		if w := want[s.Name]; s.Call != w.call || s.Exported != w.exported || s.CallDefault != (s.Name == "def") {
			t.Errorf("%s: Call = %q, Exported = %t, CallDefault = %t, want %+v", s.Name, s.Call, s.Exported, s.CallDefault, w)
		}
	}
	if !m.HasDefault {
		t.Error("HasDefault = false")
	}
	for _, e := range m.Exports {
		if wantType := e.Name == "Options" || e.Name == "typeOnly"; e.Type != wantType {
			t.Errorf("export %s: Type = %t, want %t", e.Name, e.Type, wantType)
		}
	}
}

func TestTypeMembers(t *testing.T) {
	m, err := Parse("/w/m.ts", `/** Options. */
export interface Options {
  /** Files. */
  paths?: string[];
  plain: number;
  /** Called. */
  onResult(code: number): void;
  /** Any other. */
  [key: string]: unknown;
  /** Nested. */
  server: {
    /** Inner. */
    url: string;
  };
}
/** Alias. */
type Point = { /** Left. */ x: number; y: number };
/** Union. */
export type Id = string | {
  /** Raw. */
  id: string;
};
export class C {
  /** Iterates. */
  *[Symbol.iterator]() {}
}
`)
	if err != nil {
		t.Fatal(err)
	}
	type sym struct {
		Name, Kind, Doc, Signature string
		DocLine, EndLine           int
	}
	var got []sym
	for _, s := range m.Symbols {
		if s.Call != "" || s.CallError == "" {
			t.Errorf("%s: Call = %q, CallError = %q", s.Name, s.Call, s.CallError)
		}
		got = append(got, sym{s.Name, s.Kind, s.Doc.Description.Blocks[0].Text, s.Signature, s.DocLine, s.EndLine})
	}
	want := []sym{
		{"Options", "interface", "Options.", `export interface Options {
  paths?: string[];
  plain: number;
  onResult(code: number): void;
  /** Any other. */
  [key: string]: unknown;
  server: {
    /** Inner. */
    url: string;
  };
}`, 1, 15},
		{"Options#paths", "property", "Files.", "paths?: string[]", 3, 4},
		{"Options#onResult", "method", "Called.", "onResult(code: number): void", 6, 7},
		{"Options#server", "property", "Nested.", "server: {\n    /** Inner. */\n    url: string;\n  }", 10, 14},
		{"Point", "type", "Alias.", "type Point = { x: number; y: number }", 16, 17},
		{"Point#x", "property", "Left.", "x: number", 17, 17},
		{"Id", "type", "Union.", "export type Id = string | {\n  /** Raw. */\n  id: string;\n}", 18, 22},
		{"C#[Symbol.iterator]", "method", "Iterates.", "*[Symbol.iterator]()", 24, 25},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("symbols =\n%+v\nwant\n%+v", got, want)
	}
}
