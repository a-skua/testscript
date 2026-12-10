package report

import (
	"strings"

	"github.com/a-skua/testscript/internal/extract"
)

// isScript reports whether code blocks of the language are highlighted.
func isScript(lang string) bool {
	switch lang {
	case "js", "jsx", "ts", "tsx", "test":
		return true
	}
	return false
}

// code writes escaped, highlighted code. lang is as for extract.Tokens.
func (w *writer) code(s, lang string) { w.tokens(s, extract.Tokens(s, lang)) }

func (w *writer) tokens(s string, tokens []extract.Token) {
	pos := 0
	for _, t := range tokens {
		w.text(s[pos:t.Start])
		w.raw(`<span class="tok-`, t.Kind, `">`)
		w.text(s[t.Start:t.End])
		w.raw("</span>")
		pos = t.End
	}
	w.text(s[pos:])
}

// throws is what a test block expects of a call that throws, and what the
// actual value starts with when it did.
const throws = "throws"

// expected writes the expected value of a case, or the call.
func (w *writer) expected(s string) {
	if s == throws {
		w.tokens(s, []extract.Token{{Kind: extract.TokenKeyword, End: len(throws)}})
		return
	}
	w.code(s, "ts")
}

// actual writes the actual value of a case as the runtime printed it, which
// looks like code but is not always.
func (w *writer) actual(s string, threw bool) {
	switch {
	case threw && strings.HasPrefix(s, throws+" "):
		// The rest is a message.
		w.tokens(s, []extract.Token{{Kind: extract.TokenKeyword, End: len(throws)}})
	case strings.Contains(s, "\n    at "):
		// An error with its stack trace.
		w.text(s)
	default:
		var tokens []extract.Token
		for _, t := range extract.Tokens(s, "ts") {
			// Values have no comments, but may have URLs.
			if t.Kind != extract.TokenComment {
				tokens = append(tokens, t)
			}
		}
		w.tokens(s, tokens)
	}
}
