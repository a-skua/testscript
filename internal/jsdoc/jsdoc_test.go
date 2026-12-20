package jsdoc

import (
	"reflect"
	"testing"
)

func TestParse(t *testing.T) {
	raw := `/**
 * Adds two numbers.
 *
 * Works with \` + "`number`" + `.
 *
 * @param a - left
 * @param b - right
 * @returns the sum
 *
 * @example Basic usage
 * ` + "```ts" + `
 * console.log(add(1, 2));
 *   // @ts-expect-error indented line
 * ` + "```" + `
 *
 * ` + "```test" + `
 * (1, 2): 3
 * ` + "```" + `
 */`
	c := Parse(raw)

	if got := len(c.Description.Blocks); got != 1 {
		t.Fatalf("description blocks = %d, want 1: %#v", got, c.Description.Blocks)
	}
	if got, want := c.Description.Blocks[0].Text, "Adds two numbers.\n\nWorks with \\`number`."; got != want {
		t.Errorf("description = %q, want %q", got, want)
	}

	var names []string
	for _, tag := range c.Tags {
		names = append(names, tag.Name)
	}
	if want := []string{"param", "param", "returns", "example"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("tags = %v, want %v", names, want)
	}
	if got := c.Tags[0].Head; got != "a - left" {
		t.Errorf("param head = %q", got)
	}
	// Lines of the comment: 0 is the one of "/**", which is blank.
	if got := c.Description.Blocks[0].Line; got != 1 {
		t.Errorf("description line = %d, want 1", got)
	}
	var lines []int
	for _, tag := range c.Tags {
		lines = append(lines, tag.Line)
	}
	if want := []int{5, 6, 7, 9}; !reflect.DeepEqual(lines, want) {
		t.Errorf("tag lines = %v, want %v", lines, want)
	}

	ex := c.Tags[3]
	if ex.Head != "Basic usage" {
		t.Errorf("example head = %q", ex.Head)
	}
	if len(ex.Body.Blocks) != 2 {
		t.Fatalf("example blocks = %#v", ex.Body.Blocks)
	}
	ts := ex.Body.Blocks[0]
	if ts.Kind != "code" || ts.Lang != "ts" || ts.Line != 11 {
		t.Errorf("ts block = %#v", ts)
	}
	if want := "console.log(add(1, 2));\n  // @ts-expect-error indented line"; ts.Text != want {
		t.Errorf("ts text = %q, want %q", ts.Text, want)
	}
	tb := ex.Body.Blocks[1]
	if tb.Lang != "test" || tb.Text != "(1, 2): 3" || tb.Line != 16 {
		t.Errorf("test block = %#v", tb)
	}
}

func TestParseFenceHidesTags(t *testing.T) {
	c := Parse("/**\n * ```ts\n * @decorator\n * class A {}\n * ```\n */")
	if len(c.Tags) != 0 {
		t.Fatalf("tags inside a fence must not be parsed: %#v", c.Tags)
	}
	b := c.Description.Blocks[0]
	if b.Text != "@decorator\nclass A {}" {
		t.Errorf("code = %q", b.Text)
	}
}

func TestInfoAttrs(t *testing.T) {
	c := Parse("/**\n * ```typescript ignore\n * x\n * ```\n */")
	b := c.Description.Blocks[0]
	if b.Lang != "ts" || !b.HasAttr("ignore") {
		t.Errorf("block = %#v", b)
	}
}

func TestSingleLine(t *testing.T) {
	c := Parse("/** Just a line. */")
	if len(c.Description.Blocks) != 1 || c.Description.Blocks[0].Text != "Just a line." {
		t.Errorf("got %#v", c)
	}
}

func TestParseMarkdown(t *testing.T) {
	c := ParseMarkdown("# Title\r\n\r\n@askua is no tag.\r\n\r\n```test\r\nadd(1): 2\r\n```\r\n\r\n````md\r\n```ts\r\nx\r\n```\r\n````\r\n")
	want := []Block{
		{Kind: "text", Text: "# Title\n\n@askua is no tag.", Line: 0},
		{Kind: "code", Text: "add(1): 2", Info: "test", Lang: "test", Attrs: []string{}, Line: 5},
		{Kind: "code", Text: "```ts\nx\n```", Info: "md", Lang: "md", Attrs: []string{}, Line: 9},
	}
	if len(c.Tags) != 0 || !reflect.DeepEqual(c.Description.Blocks, want) {
		t.Errorf("ParseMarkdown() = %#v", c)
	}
}
