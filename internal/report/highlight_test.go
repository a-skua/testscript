package report

import (
	"html"
	"regexp"
	"testing"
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
