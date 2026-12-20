// Package testblock parses the body of a ```test code block.
//
// Each non-blank line has the form
//
//	(arguments): expected
//	name(arguments): expected
//
// meaning "calling the documented function, or the export called name, with
// arguments returns a value equal to expected". A name may be a dotted path,
// such as Point.origin, but no other expression. Both sides are JavaScript/TypeScript expressions, so
// anything from 1 to { a: [1, 2] } or new Map([[1, "a"]]) works. The special
// right-hand side `throws` expects the call to throw (or reject).
// A line starting with // is an error, not a comment: what it would say
// belongs to an @example tag above a test block of its own, where the report
// and JSR show it as a title.
package testblock

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/a-skua/testscript/internal/extract"
)

// Case is one line of a test block.
type Case struct {
	// Line is the 0-based line within the block.
	Line int `json:"line"`
	// Source is the line as written.
	Source string `json:"source"`
	// Name is the name or dotted path before the arguments, e.g. "add" or
	// "Point.origin". Empty when the case calls the documented function.
	Name string `json:"name,omitempty"`
	// Args is the text between the outer parentheses.
	Args string `json:"args"`
	// Expected is the expression after the colon.
	Expected string `json:"expected"`
	// Throws is set when Expected is the keyword `throws`.
	Throws bool `json:"throws,omitempty"`
}

// Error is a line that could not be parsed.
type Error struct {
	Line    int    `json:"line"`
	Source  string `json:"source"`
	Message string `json:"message"`
}

func (e Error) Error() string {
	return fmt.Sprintf("line %d: %s: %s", e.Line+1, e.Message, e.Source)
}

// commentError is the message of a line starting with //.
const commentError = "a test block has no comments: write `@example <comment>` (in Markdown, a heading) above a test block of its own"

// Parse parses every line of a test block.
func Parse(body string) ([]Case, []Error) {
	var cases []Case
	var errs []Error
	for i, l := range strings.Split(body, "\n") {
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "//") {
			errs = append(errs, Error{Line: i, Source: t, Message: commentError})
			continue
		}
		c, err := parseLine(t)
		if err != "" {
			errs = append(errs, Error{Line: i, Source: t, Message: err})
			continue
		}
		c.Line = i
		cases = append(cases, c)
	}
	return cases, errs
}

func parseLine(t string) (Case, string) {
	source := t
	name := t[:max(strings.IndexByte(t, '('), 0)]
	t = t[len(name):]
	if !strings.HasPrefix(t, "(") || name != "" && !isPath(name) {
		return Case{}, "expected `(arguments): expected` or `name(arguments): expected`"
	}
	end := extract.ArgumentsEnd(t)
	if end < 0 {
		// Not valid: find what was probably meant, for a better message.
		end = matchParen(t)
	}
	if end < 0 {
		return Case{}, "unbalanced parentheses"
	}
	rest := strings.TrimSpace(t[end+1:])
	if !strings.HasPrefix(rest, ":") {
		return Case{}, "expected `:` after the arguments"
	}
	expected := strings.TrimSpace(rest[1:])
	if expected == "" {
		return Case{}, "missing the expected value after `:`"
	}
	return Case{
		Source:   source,
		Name:     name,
		Args:     strings.TrimSpace(t[1:end]),
		Expected: expected,
		Throws:   expected == "throws",
	}, ""
}

// isPath reports whether s is an identifier or several joined by dots.
func isPath(s string) bool {
	for _, id := range strings.Split(s, ".") {
		if id == "" {
			return false
		}
		for i, r := range id {
			start := r == '$' || r == '_' || unicode.IsLetter(r) || unicode.Is(unicode.Nl, r)
			if !start && (i == 0 || !unicode.In(r, unicode.Mn, unicode.Mc, unicode.Nd, unicode.Pc)) {
				return false
			}
		}
	}
	return true
}

// matchParen returns the index of the parenthesis closing t[0], skipping
// strings, template literals and nested brackets, or -1.
func matchParen(t string) int {
	var stack []byte
	for i := 0; i < len(t); i++ {
		switch ch := t[i]; ch {
		case '\'', '"', '`':
			j := skipString(t, i)
			if j < 0 {
				return -1
			}
			i = j
		case '(', '[', '{':
			stack = append(stack, ch)
		case ')', ']', '}':
			if len(stack) == 0 || stack[len(stack)-1] != opening(ch) {
				return -1
			}
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				return i
			}
		}
	}
	return -1
}

func opening(ch byte) byte {
	switch ch {
	case ')':
		return '('
	case ']':
		return '['
	}
	return '{'
}

// skipString returns the index of the quote closing the string starting at
// t[i], or -1. Template literal substitutions are not interpreted, which is
// fine for finding the end of the argument list.
func skipString(t string, i int) int {
	q := t[i]
	for j := i + 1; j < len(t); j++ {
		switch t[j] {
		case '\\':
			j++
		case q:
			return j
		}
	}
	return -1
}
