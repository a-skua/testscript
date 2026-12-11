package report

import (
	"strings"
	"testing"

	"github.com/a-skua/testscript/internal/plan"
)

func TestRenderLinks(t *testing.T) {
	a := "/** Uses {@link parse}, {@linkcode Point#norm}, {@link Point.norm}, {@linkplain Options.check | the check option},\n" +
		" * {@link parse the parser}, {@link https://example.com/a?b&c}, {@link nowhere} and `{@link parse}`.\n" +
		" * @param x - see {@link parse}\n" +
		" * @returns {@linkcode Point}\n" +
		" * @example With {@link Options}\n" +
		" * ```ts ignore\n * x;\n * ```\n" +
		" */\nexport function use(x: number) {}\n" +
		"/** Options. */\nexport interface Options { check?: boolean }\n" +
		"/** A point. */\nexport class Point {\n  /** Its norm. */\n  norm(): number { return 0; }\n}\n"
	b := "/** Parses in b. */\nexport function parse() {}\n"
	c := "/** Parses in c, which a.ts does not have. */\nexport function parse() {}\n"
	p := plan.Build([]plan.Input{{Path: "/w/a.ts", Text: a}, {Path: "/w/b.ts", Text: b}, {Path: "/w/c.ts", Text: c}})
	out, err := Render(p, nil, Meta{Root: "/w"}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	parse := `href="#sym-parse-10000"` // the first file that has it
	for _, s := range []string{
		`<a ` + parse + `>parse</a>`,
		`<a href="#sym-Point-norm-3"><code>Point#norm</code></a>`,
		`<a href="#sym-Point-norm-3">Point.norm</a>`,    // . for an instance member
		`<a href="#sym-Options-1">the check option</a>`, // an undocumented member links to its owner
		`<a ` + parse + `>the parser</a>`,
		`<a href="https://example.com/a?b&amp;c">https://example.com/a?b&amp;c</a>`,
		` nowhere and `,                                 // no link
		`<code>{@link parse}</code>`,                    // not in code spans
		`see <a ` + parse + `>parse</a>`,                // @param
		`<a href="#sym-Point-2"><code>Point</code></a>`, // @returns
		`With <a href="#sym-Options-1">Options</a>`,     // @example
	} {
		if !strings.Contains(out.Content, s) {
			t.Errorf("HTML lacks %q", s)
		}
	}
}

func TestRenderLinksSameFileFirst(t *testing.T) {
	a := "/** A. */\nexport function parse() {}\n"
	b := "/** See {@link parse}. */\nexport function parse() {}\n"
	p := plan.Build([]plan.Input{{Path: "/w/a.ts", Text: a}, {Path: "/w/b.ts", Text: b}})
	out, err := Render(p, nil, Meta{Root: "/w"}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if want := `See <a href="#sym-parse-10000">parse</a>`; !strings.Contains(out.Content, want) {
		t.Errorf("HTML lacks %q", want)
	}
}

func TestRenderLinksOtherSpellingInSameFileFirst(t *testing.T) {
	// a.ts has the static Point.norm, b.ts the instance member Point#norm.
	a := "/** A. */\nexport class Point {\n  /** Static. */\n  static norm(): number { return 0; }\n}\n"
	b := "/** See {@link Point.norm}. */\nexport class Point {\n  /** Instance. */\n  norm(): number { return 0; }\n}\n"
	c := "/** See {@link Point#norm}. */\nexport function f() {}\n"
	p := plan.Build([]plan.Input{{Path: "/w/a.ts", Text: a}, {Path: "/w/b.ts", Text: b}, {Path: "/w/c.ts", Text: c}})
	out, err := Render(p, nil, Meta{Root: "/w"}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`See <a href="#sym-Point-norm-10001">Point.norm</a>`, // b.ts's own, though a.ts has the spelling
		`See <a href="#sym-Point-norm-1">Point#norm</a>`,     // the first file with either spelling
	} {
		if !strings.Contains(out.Content, want) {
			t.Errorf("HTML lacks %q", want)
		}
	}
}
