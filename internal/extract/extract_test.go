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
	if m.Symbols[0].Line != 7 || m.Symbols[0].DocLine != 6 {
		t.Errorf("add lines = %d, %d", m.Symbols[0].Line, m.Symbols[0].DocLine)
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
