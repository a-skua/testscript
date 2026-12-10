package extract

import (
	"strings"
	"testing"
)

func TestTokens(t *testing.T) {
	for _, tt := range []struct{ code, want, lang string }{
		{`const a = add(1, 2n); // three`, `k:const n:1 n:2n c:// three`, "ts"},
		{"/* a */ f() /* b */", `c:/* a */ c:/* b */`, "ts"},
		{`import { type A, b as c } from "./a.ts";`, `k:import k:type k:as k:from s:"./a.ts"`, "ts"},
		{`export async function f(a: number, b?: string): Promise<void> {`, `k:export k:async k:function k:number k:string k:void`, "ts"},
		// Names that are keywords elsewhere.
		{`{ type: 1, from: 2, default: 3, number: 4 }`, `n:1 n:2 n:3 n:4`, "ts"},
		{`Array.from(a); a.delete(b); const type = of;`, `k:const`, "ts"},
		{`[null, true, undefined]`, `k:null k:true k:undefined`, "ts"},
		// Templates, with braces and templates in substitutions.
		{"`a${{ b: `c${1}` }.b}d` + 2", "s:`a${ s:`c${ n:1 s:}` s:}d` n:2", "ts"},
		// Regular expressions and divisions.
		{`a.match(/[/"]x/g); b / 2 / c; (d) / 3`, `s:/[/"]x/g n:2 n:3`, "ts"},
		// Printed values, which are not valid code.
		{`_Ok { value: [ 'a', -1.5 ], f: [Function: g] }`, `s:'a' n:1.5`, "ts"},
		{`Map(1) { "あ" => 1 }`, `n:1 s:"あ" n:1`, "ts"},
		{"can't\nconst x", `k:const`, "ts"},
		{"`open", ``, "ts"},
		{"}}} ${ \x00 \xff", ``, "ts"},
		{``, ``, "ts"},
		// Slashes that only the parser understands.
		{`if (ok) /a"/.test(v); const n = (1) / 2;`, `k:if s:/a"/ k:const n:1 n:2`, "js"},
		{`x++ / 2; x-- / 3; const n = 4;`, `n:2 n:3 k:const n:4`, "ts"},
		{`const el = <div>{1}</div>; const n = 2;`, `k:const n:1 k:const n:2`, "tsx"},
		{`const el = <label for="a">can't if 1 // no {"b"}<br /> / </label>; f(2);`, `k:const s:"a" s:"b" n:2`, "jsx"},
		// The same in code that is not valid.
		{`x++ / 2; const n = 3; )`, `n:2 k:const n:3`, "ts"},
		{`<div>{1}</div>; const n = 2; )`, `n:1 k:const n:2`, "tsx"},
	} {
		var got []string
		pos := 0
		for _, tok := range Tokens(tt.code, tt.lang) {
			if tok.Start < pos || tok.End <= tok.Start || tok.End > len(tt.code) {
				t.Fatalf("%s: bad token %+v after %d", tt.code, tok, pos)
			}
			pos = tok.End
			got = append(got, tok.Kind[:1]+":"+tt.code[tok.Start:tok.End])
		}
		if s := strings.Join(got, " "); s != tt.want {
			t.Errorf("%s\n got %s\nwant %s", tt.code, s, tt.want)
		}
	}
}

func FuzzTokens(f *testing.F) {
	f.Add("`a${{ b: `c${1}` }.b}d` / 2 // x")
	f.Add("const a = <b c=\"d\">e {/f/} // g</b>;")
	f.Fuzz(func(t *testing.T, code string) {
		for _, lang := range []string{"ts", "tsx"} {
			pos := 0
			for _, tok := range Tokens(code, lang) {
				if tok.Start < pos || tok.End <= tok.Start || tok.End > len(code) {
					t.Fatalf("%s: bad token %+v after %d", lang, tok, pos)
				}
				pos = tok.End
			}
		}
	})
}
