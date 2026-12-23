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
		{Kind: "text", Text: "# Title\n\n@askua is no tag.", Line: 0, Headings: []int{0}},
		{Kind: "code", Text: "add(1): 2", Info: "test", Lang: "test", Attrs: []string{}, Line: 5},
		{Kind: "code", Text: "```ts\nx\n```", Info: "md", Lang: "md", Attrs: []string{}, Line: 9},
	}
	if len(c.Tags) != 0 || !reflect.DeepEqual(c.Description.Blocks, want) {
		t.Errorf("ParseMarkdown() = %#v", c)
	}
}

func TestParseMarkdownFences(t *testing.T) {
	type block struct {
		kind, info, text string
		line             int
	}
	for _, tt := range []struct {
		name, src string
		want      []block
	}{
		{"HTML comment", "<!--\n```ts\nx\n```\n-->\n", []block{{"text", "", "<!--\n```ts\nx\n```\n-->", 0}}},
		{"indented code", "a\n\n    ```ts\n    x\n    ```\n", []block{{"text", "", "a\n\n    ```ts\n    x\n    ```", 0}}},
		{"indented code first", "```sh\ny\n```\n\n    ```ts\n    x\n    ```\n",
			[]block{{"code", "sh", "y", 1}, {"text", "", "    ```ts\n    x\n    ```", 4}}},
		{"quote", "> a\n>\n> ```ts\n> x\n>\n>   y\n> ```\n>\n> b\n",
			[]block{{"text", "", "> a\n>", 0}, {"code", "ts", "x\n\n  y", 3}, {"text", "", ">\n> b", 7}}},
		{"list", "1.  a\n\n    ```ts\n    x\n    ```\n\n    b\n- ```js\n  y\n  ```\n",
			[]block{{"text", "", "1.  a", 0}, {"code", "ts", "x", 3}, {"text", "", "b", 6}, {"code", "js", "y", 8}}},
		{"empty", "```ts\n```\na\n", []block{{"code", "ts", "", 1}, {"text", "", "a", 2}}},
		{"no language", "```\nx\n```\na\n", []block{{"code", "", "x", 1}, {"text", "", "a", 3}}},
		{"adjacent", "```ts\nx\n```\n~~~js\ny\n~~~\n", []block{{"code", "ts", "x", 1}, {"code", "js", "y", 4}}},
		{"not closed", "```ts\nx", []block{{"code", "ts", "x", 1}}},
		{"blank lines", "```ts\n\nx\n\n```\n", []block{{"code", "ts", "\nx\n", 1}}},
	} {
		var got []block
		for _, b := range ParseMarkdown(tt.src).Description.Blocks {
			got = append(got, block{b.Kind, b.Info, b.Text, b.Line})
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %#v, want %#v", tt.name, got, tt.want)
		}
	}
}

func TestParseMarkdownHeadings(t *testing.T) {
	src := "\n# A\n\n- b\n\n  ```ts\n  x\n  ```\n\n  ## In a list\n\n> ## In a quote\n\nC\n---\n\n```ts\n## code\n```\n## D\n"
	var got [][]int
	for _, b := range ParseMarkdown(src).Description.Blocks {
		got = append(got, b.Headings)
	}
	if want := [][]int{{0}, nil, {4}, nil, {0}}; !reflect.DeepEqual(got, want) {
		t.Errorf("headings = %v, want %v", got, want)
	}
}
