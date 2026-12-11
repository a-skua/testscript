package report

import (
	"html"
	"regexp"
	"strings"
	"testing"

	"github.com/a-skua/testscript/internal/extract"
)

func TestHighlight(t *testing.T) {
	tags := regexp.MustCompile(`<[^>]*>`)
	for _, tt := range []struct {
		name, in, want string
		write          func(*writer, string)
	}{
		{"code", `f("<b>", 1) // &`, `f(<span class="tok-string">&#34;&lt;b&gt;&#34;</span>, <span class="tok-number">1</span>) <span class="tok-comment">// &amp;</span>`, func(w *writer, s string) { w.code(s, "ts") }},
		{"expected throws", "throws", `<span class="tok-keyword">throws</span>`, (*writer).expected},
		{"threw", `throws Error: "a" is 1`, `<span class="tok-keyword">throws</span> Error: &#34;a&#34; is 1`, func(w *writer, s string) { w.actual(s, true) }},
		{"value", "{ a: 1, b: http://x }", `{ a: <span class="tok-number">1</span>, b: http://x }`, func(w *writer, s string) { w.actual(s, false) }},
		{"error value", "Error: 1\n    at f (/w/m.ts:3:4)", "Error: 1\n    at f (/w/m.ts:3:4)", func(w *writer, s string) { w.actual(s, false) }},
	} {
		w := &writer{}
		tt.write(w, tt.in)
		if got := w.String(); got != tt.want {
			t.Errorf("%s:\n got %s\nwant %s", tt.name, got, tt.want)
		}
		if text := html.UnescapeString(tags.ReplaceAllString(w.String(), "")); text != tt.in {
			t.Errorf("%s: the text became %q", tt.name, text)
		}
	}
}

func TestActualValue(t *testing.T) {
	expected := `{ type: "object", members: [{ key: "a", value: { type: "number", value: 1, raw: "1" } }, { key: "a", value: { type: "number", value: 2, raw: "2" } }] }`
	node := "{\n  type: 'object',\n  members: [\n    { key: 'a', value: { type: 'number', value: 1, raw: '1' } },\n    { key: 'a', value: { type: 'number', value: 2, raw: '2' } }\n  ]\n}"
	want := strings.ReplaceAll(extract.FormatExpression(expected, caseWidth), `"`, `'`)
	if got, ok := actualValue(node); !ok || got != want {
		t.Errorf("node: got\n%s\nwant\n%s", got, want)
	}
	for _, tt := range []struct{ in, want string }{
		{"7", "7"},
		{"[ 1, 2 ]", "[ 1, 2 ]"},
		{"[\n  1,\n  2\n]", "[ 1, 2 ]"},
		{"{\n  s: 'x\\n  y',\n  t: `a\n    b`\n}", "{ s: 'x\\n  y', t: `a\n    b` }"},
	} {
		if got, ok := flatten(tt.in); !ok || got != tt.want {
			t.Errorf("flatten(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
	for _, s := range []string{
		"{\n  m: Map(1) { 'a' => 1 },\n  aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa: 1\n}",
		"Error: 1\n    at f (/w/m.ts:3:4)",
		"throws Error: aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		// Short, but not an expression.
		"Foo {\n  a: 1\n}",
		// The text of a symbol is not quoted.
		"{\n  s: Symbol(a\n  b)\n}",
		"Symbol(a [ b ])",
	} {
		if got, ok := actualValue(s); ok || got != s {
			t.Errorf("actualValue(%q) = %q, %v; want it as it is", s, got, ok)
		}
	}
}
