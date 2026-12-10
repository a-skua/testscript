package extract

import (
	"strings"
	"testing"
)

func TestTokens(t *testing.T) {
	for _, tt := range []struct{ code, want string }{
		{`const a = add(1, 2n); // three`, `k:const n:1 n:2n c:// three`},
		{"/* a */ f() /* b */", `c:/* a */ c:/* b */`},
		{`import { type A, b as c } from "./a.ts";`, `k:import k:type k:as k:from s:"./a.ts"`},
		{`export async function f(a: number, b?: string): Promise<void> {`, `k:export k:async k:function k:number k:string k:void`},
		// Names that are keywords elsewhere.
		{`{ type: 1, from: 2, default: 3, number: 4 }`, `n:1 n:2 n:3 n:4`},
		{`Array.from(a); a.delete(b); const type = of;`, `k:const`},
		{`[null, true, undefined]`, `k:null k:true k:undefined`},
		// Templates, with braces and templates in substitutions.
		{"`a${{ b: `c${1}` }.b}d` + 2", "s:`a${ s:`c${ n:1 s:}` s:}d` n:2"},
		// Regular expressions and divisions.
		{`a.match(/[/"]x/g); b / 2 / c; (d) / 3`, `s:/[/"]x/g n:2 n:3`},
		// Printed values, which are not valid code.
		{`_Ok { value: [ 'a', -1.5 ], f: [Function: g] }`, `s:'a' n:1.5`},
		{`Map(1) { "あ" => 1 }`, `n:1 s:"あ" n:1`},
		{"can't\nconst x", `k:const`},
		{"`open", ``},
		{"}}} ${ \x00 \xff", ``},
		{``, ``},
	} {
		var got []string
		pos := 0
		for _, tok := range Tokens(tt.code) {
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
	f.Fuzz(func(t *testing.T, code string) {
		pos := 0
		for _, tok := range Tokens(code) {
			if tok.Start < pos || tok.End <= tok.Start || tok.End > len(code) {
				t.Fatalf("bad token %+v after %d", tok, pos)
			}
			pos = tok.End
		}
	})
}
