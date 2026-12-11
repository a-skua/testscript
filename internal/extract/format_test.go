package extract

import (
	"strings"
	"testing"
)

func TestFormatExpression(t *testing.T) {
	for _, tt := range []struct{ name, in, want string }{
		{"short", "add(1,  2)", "add(1,  2)"},
		{"object", `{ debit: [{ title: "A", amount: 1 }], credit: [] }`,
			"{\n  debit: [\n    { title: \"A\", amount: 1 }\n  ],\n  credit: []\n}"},
		{"comma at the limit", `{ a: ["aaaaaaaaaa", "bbbbbbbbb"], b: 1 }`,
			"{\n  a: [\n    \"aaaaaaaaaa\",\n    \"bbbbbbbbb\"\n  ],\n  b: 1\n}"},
		{"single argument", `ok({ first: "aaaaaaaaaa", second: "bbbbbb" })`,
			"ok({\n  first: \"aaaaaaaaaa\",\n  second: \"bbbbbb\"\n})"},
		{"arguments", `new Pair<string>("aaaaaaaaaaaaaaa", "bbbbbbbb",)`,
			"new Pair<string>(\n  \"aaaaaaaaaaaaaaa\",\n  \"bbbbbbbb\",\n)"},
		{"method chain", `rec("aaaaaaaaaaaaaaa", "bbbbbbbbbbbb").unwrap()`,
			"rec(\n  \"aaaaaaaaaaaaaaa\",\n  \"bbbbbbbbbbbb\"\n).unwrap()"},
		{"spread and as", `[...["aaaaaaaaaaaaaaaa", "bbbbbbbbbbbb"]] as string[]`,
			"[\n  ...[\n    \"aaaaaaaaaaaaaaaa\",\n    \"bbbbbbbbbbbb\"\n  ]\n] as string[]"},
		{"trailing comment", `["aaaaaaaaaaaaaaaa", "bbbbbbbbbbbb"] // , why`,
			"[\n  \"aaaaaaaaaaaaaaaa\",\n  \"bbbbbbbbbbbb\"\n] // , why"},
		{"wide characters", `["ああああああああああ", "いいいいいい"]`, `["ああああああああああ", "いいいいいい"]`},
		// Left alone.
		{"string", `"a, b, [c, d], { e: f }, (g, h), i, j, k"`, ""},
		{"comment between items", `["aaaaaaaaaaaaaaa", /* b */ "bbbbbbbbbb"]`, ""},
		{"hole", `["aaaaaaaaaaaaaaa", , "bbbbbbbbbbbbbbbbbb"]`, ""},
		{"function", `(a, b) => { return [a, b, a, b, a, b, a]; }`, ""},
		{"syntax error", `["aaaaaaaaaaaaaaa" "bbbbbbbbbbbbbbbbbbbbb"]`, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			want := tt.want
			if want == "" {
				want = tt.in
			}
			got := FormatExpression(tt.in, 32)
			if got != want {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
			if a, b := strings.Join(strings.Fields(got), ""), strings.Join(strings.Fields(tt.in), ""); a != b {
				t.Errorf("changed more than whitespace: %s", got)
			}
		})
	}
}

func TestParseExpression(t *testing.T) {
	for _, tt := range []struct {
		in string
		ok bool
	}{
		{"{ a: 1 }", true},
		{"Foo { a: 1 }", false},
		{`Map(1) { "a" => 1 }`, false},
	} {
		if got, ok := ParseExpression(tt.in, 32); ok != tt.ok || got != tt.in {
			t.Errorf("ParseExpression(%q) = %q, %v", tt.in, got, ok)
		}
	}
}
