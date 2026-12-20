// Package jsdoc turns the raw text of a /** ... */ comment into sections
// (the description and each @tag) made of markdown text and fenced code
// blocks. It reads Markdown files the same way, as a comment without tags.
package jsdoc

import (
	"strings"
)

// Comment is a parsed JSDoc comment.
type Comment struct {
	// Description is the text before the first tag.
	Description Section `json:"description"`
	Tags        []Tag   `json:"tags"`
}

// Tag is one @tag of a comment.
type Tag struct {
	Name string `json:"name"`
	// Head is the rest of the tag's first line, e.g. "a - the first operand"
	// for "@param a - the first operand" or the title of an @example.
	Head string `json:"head"`
	// Line is the 0-based line within the comment of the tag (and its Head).
	Line int     `json:"line"`
	Body Section `json:"body"`
}

// Section is a sequence of markdown text and fenced code blocks.
type Section struct {
	Blocks []Block `json:"blocks"`
}

// Block is either markdown text or a fenced code block.
type Block struct {
	// Kind is "text" or "code".
	Kind string `json:"kind"`
	Text string `json:"text"`
	// Info is the whole info string of a code fence, e.g. "ts ignore".
	Info string `json:"info,omitempty"`
	// Lang is the normalized language of a code block: js, jsx, ts, tsx,
	// test, or the info string's first word as written for anything else.
	Lang string `json:"lang,omitempty"`
	// Attrs are the words of the info string after the language.
	Attrs []string `json:"attrs,omitempty"`
	// Line is the 0-based line within the comment where the block's content
	// starts.
	Line int `json:"line"`
}

// HasAttr reports whether the code block's info string carries attr.
func (b Block) HasAttr(attr string) bool {
	for _, a := range b.Attrs {
		if a == attr {
			return true
		}
	}
	return false
}

// Lines strips the comment delimiters and leading " * " of every line.
// The i-th returned line is the i-th line of the raw comment.
func Lines(raw string) []string {
	raw = strings.TrimPrefix(raw, "/**")
	raw = strings.TrimSuffix(raw, "*/")
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	for i, l := range lines {
		t := strings.TrimLeft(l, " \t")
		if strings.HasPrefix(t, "*") {
			t = t[1:]
			if strings.HasPrefix(t, " ") {
				t = t[1:]
			}
			lines[i] = t
		} else if i == 0 {
			lines[i] = strings.TrimPrefix(l, " ")
		} else {
			// A line without the leading "*": keep its indentation.
			lines[i] = l
		}
	}
	// The last line usually holds only the whitespace before "*/".
	if n := len(lines); n > 1 && strings.TrimSpace(lines[n-1]) == "" {
		lines = lines[:n-1]
	}
	return lines
}

// Parse parses the raw text of a /** ... */ comment.
func Parse(raw string) Comment {
	lines := Lines(raw)
	var c Comment

	type pending struct {
		tag   *Tag
		start int
		lines []string
	}
	cur := pending{start: 0}
	flush := func() {
		sec := parseSection(cur.lines, cur.start)
		if cur.tag == nil {
			c.Description = sec
		} else {
			cur.tag.Body = sec
			c.Tags = append(c.Tags, *cur.tag)
		}
	}

	var fence string
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if fence != "" {
			if isClosingFence(t, fence) {
				fence = ""
			}
			cur.lines = append(cur.lines, l)
			continue
		}
		if f, _ := openingFence(t); f != "" {
			fence = f
			cur.lines = append(cur.lines, l)
			continue
		}
		if strings.HasPrefix(t, "@") && len(t) > 1 && isTagChar(t[1]) {
			flush()
			name, head, _ := strings.Cut(t[1:], " ")
			cur = pending{tag: &Tag{Name: name, Head: strings.TrimSpace(head), Line: i}, start: i + 1}
			continue
		}
		cur.lines = append(cur.lines, l)
	}
	flush()
	return c
}

// ParseMarkdown parses a Markdown file. What looks like a tag is text, and
// the lines count from the start of the file.
func ParseMarkdown(text string) Comment {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	return Comment{Description: parseSection(lines, 0)}
}

func isTagChar(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// openingFence returns the fence marker (e.g. "```") and the info string if
// t opens a fenced code block.
func openingFence(t string) (string, string) {
	for _, ch := range []byte{'`', '~'} {
		n := 0
		for n < len(t) && t[n] == ch {
			n++
		}
		if n >= 3 {
			info := strings.TrimSpace(t[n:])
			if ch == '`' && strings.Contains(info, "`") {
				return "", ""
			}
			return t[:n], info
		}
	}
	return "", ""
}

func isClosingFence(t, fence string) bool {
	if !strings.HasPrefix(t, fence) {
		return false
	}
	return strings.Trim(t, fence[:1]) == ""
}

// parseSection splits lines into text and code blocks. start is the comment
// line of lines[0].
func parseSection(lines []string, start int) Section {
	var sec Section
	var text []string
	textStart := start
	flushText := func() {
		s := strings.TrimSpace(strings.Join(text, "\n"))
		if s != "" {
			sec.Blocks = append(sec.Blocks, Block{Kind: "text", Text: s, Line: textStart})
		}
		text = nil
	}
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		t := strings.TrimSpace(l)
		fence, info := openingFence(t)
		if fence == "" {
			if len(text) == 0 {
				// The text is trimmed, so it starts at its first line that
				// is not blank.
				if t == "" {
					continue
				}
				textStart = start + i
			}
			text = append(text, l)
			continue
		}
		flushText()
		indent := len(l) - len(strings.TrimLeft(l, " \t"))
		var code []string
		j := i + 1
		for ; j < len(lines); j++ {
			if isClosingFence(strings.TrimSpace(lines[j]), fence) {
				break
			}
			code = append(code, dedent(lines[j], indent))
		}
		lang, attrs := normalizeInfo(info)
		sec.Blocks = append(sec.Blocks, Block{
			Kind:  "code",
			Text:  strings.Join(code, "\n"),
			Info:  info,
			Lang:  lang,
			Attrs: attrs,
			Line:  start + i + 1,
		})
		i = j
	}
	flushText()
	return sec
}

func dedent(l string, n int) string {
	for n > 0 && len(l) > 0 && (l[0] == ' ' || l[0] == '\t') {
		l = l[1:]
		n--
	}
	return l
}

func normalizeInfo(info string) (string, []string) {
	fields := strings.Fields(strings.ReplaceAll(info, ",", " "))
	if len(fields) == 0 {
		return "", nil
	}
	lang := strings.ToLower(fields[0])
	switch lang {
	case "js", "javascript", "mjs", "cjs":
		lang = "js"
	case "ts", "typescript", "mts", "cts":
		lang = "ts"
	}
	return lang, fields[1:]
}
