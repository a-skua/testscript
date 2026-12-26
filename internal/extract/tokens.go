package extract

import (
	"strings"

	ts "github.com/microsoft/TypeScript/tsc/shim/testscript"
)

// Kinds of tokens, for syntax highlighting.
const (
	TokenComment = "comment"
	TokenKeyword = "keyword"
	TokenNumber  = "number"
	TokenString  = "string"
)

// Token is a part of some code that is worth highlighting.
type Token struct {
	Kind string
	// Start and End are byte offsets.
	Start, End int
}

// Tokens finds the comments, keywords, numbers and strings (which include
// templates and regular expressions) of JavaScript or TypeScript code, in
// order. lang is js, jsx, ts or tsx. The code need not be valid: what makes no
// sense is left out.
func Tokens(code, lang string) (tokens []Token) {
	defer func() {
		if recover() != nil {
			tokens = nil
		}
	}()
	syntax := parseSyntax(code, lang)
	s := ts.NewScanner()
	s.SetText(code)
	add := func(kind string, start, end int) {
		tokens = append(tokens, Token{Kind: kind, Start: start, End: end})
	}
	prev := ts.KindUnknown
	// The number of open braces in each template substitution we are in.
	var braces []int
	for {
		if end, ok := syntax.jsxText[s.TokenEnd()]; ok {
			s.ResetPos(end)
		}
		kind := s.Scan()
		if trivia := code[s.TokenFullStart():s.TokenStart()]; strings.Contains(trivia, "/") {
			from := s.TokenFullStart() + strings.Index(trivia, "/")
			add(TokenComment, from, from+len(strings.TrimSpace(code[from:s.TokenStart()])))
		}
		if kind == ts.KindEndOfFile {
			return tokens
		}
		switch kind {
		case ts.KindSlashToken, ts.KindSlashEqualsToken:
			if syntax.startsRegExp(prev, s.TokenStart()) {
				kind = s.ReScanSlashToken()
			}
		case ts.KindOpenBraceToken:
			if len(braces) > 0 {
				braces[len(braces)-1]++
			}
		case ts.KindCloseBraceToken:
			if n := len(braces); n > 0 && braces[n-1] > 0 {
				braces[n-1]--
			} else if n > 0 {
				kind = s.ReScanTemplateToken(false)
			}
		}
		start, end := s.TokenStart(), s.TokenEnd()
		switch {
		case s.TokenFlags()&ts.TokenFlagsUnterminated != 0:
			// Most likely no string at all, such as the ' of "can't".
		case kind == ts.KindNumericLiteral, kind == ts.KindBigIntLiteral:
			add(TokenNumber, start, end)
		case kind == ts.KindStringLiteral, kind == ts.KindRegularExpressionLiteral,
			kind >= ts.KindNoSubstitutionTemplateLiteral && kind <= ts.KindTemplateTail:
			add(TokenString, start, end)
		case isKeyword(prev, kind, code[end:]):
			add(TokenKeyword, start, end)
		}
		switch kind {
		case ts.KindTemplateHead:
			braces = append(braces, 0)
		case ts.KindTemplateTail:
			if len(braces) > 0 {
				braces = braces[:len(braces)-1]
			}
		}
		prev = kind
	}
}

// syntax is what the scanner cannot tell without parsing the code.
type syntax struct {
	// valid is set when the code has no syntax errors. Otherwise the rest is
	// empty.
	valid bool
	// regExps has the offsets of the regular expressions.
	regExps map[int]bool
	// jsxText maps the start of each text in JSX to its end.
	jsxText map[int]int
}

func parseSyntax(code, lang string) syntax {
	f, err := parse("/__testscript_tokens."+lang, code)
	if err != nil || len(f.sf.Diagnostics()) > 0 {
		return syntax{}
	}
	s := syntax{valid: true, regExps: map[int]bool{}, jsxText: map[int]int{}}
	var visit func(n *ts.Node) bool
	visit = func(n *ts.Node) bool {
		switch n.Kind {
		case ts.KindRegularExpressionLiteral:
			s.regExps[f.start(n)] = true
		case ts.KindJsxText:
			s.jsxText[n.Pos()] = n.End()
		}
		return n.ForEachChild(visit)
	}
	for _, n := range f.sf.Statements.Nodes {
		visit(n)
	}
	return s
}

// startsRegExp reports whether the slash at pos, after a token of kind prev,
// starts a regular expression. It guesses when the code is not valid.
func (s syntax) startsRegExp(prev ts.Kind, pos int) bool {
	if s.valid {
		return s.regExps[pos]
	}
	// </ is a closing tag.
	return prev != ts.KindLessThanToken && !endsOperand(prev)
}

// endsOperand reports whether a slash after a token of this kind most likely
// divides.
func endsOperand(k ts.Kind) bool {
	switch k {
	case ts.KindCloseParenToken, ts.KindCloseBracketToken, ts.KindCloseBraceToken,
		ts.KindIdentifier, ts.KindPrivateIdentifier, ts.KindTemplateTail, ts.KindPlusPlusToken, ts.KindMinusMinusToken,
		ts.KindThisKeyword, ts.KindSuperKeyword, ts.KindNullKeyword, ts.KindTrueKeyword, ts.KindFalseKeyword:
		return true
	}
	return k >= ts.KindFirstLiteralToken && k <= ts.KindLastLiteralToken ||
		k > ts.KindLastReservedWord && k <= ts.KindLastKeyword
}

// isKeyword reports whether a token of kind k, between a token of kind prev
// and the code rest, is used as a keyword and not as a name.
func isKeyword(prev, k ts.Kind, rest string) bool {
	if k < ts.KindFirstKeyword || k > ts.KindLastKeyword || prev == ts.KindDotToken || prev == ts.KindQuestionDotToken {
		return false
	}
	switch k {
	case ts.KindNullKeyword, ts.KindTrueKeyword, ts.KindFalseKeyword, ts.KindThisKeyword, ts.KindUndefinedKeyword:
		return true
	case ts.KindAnyKeyword, ts.KindBooleanKeyword, ts.KindNeverKeyword, ts.KindNumberKeyword, ts.KindObjectKeyword,
		ts.KindStringKeyword, ts.KindSymbolKeyword, ts.KindUnknownKeyword, ts.KindBigIntKeyword:
		switch prev {
		case ts.KindColonToken, ts.KindBarToken, ts.KindAmpersandToken, ts.KindLessThanToken, ts.KindAsKeyword,
			ts.KindEqualsGreaterThanToken, ts.KindCommaToken, ts.KindReadonlyKeyword, ts.KindIsKeyword, ts.KindSatisfiesKeyword:
			return !strings.HasPrefix(strings.TrimSpace(rest), ":")
		}
		return false
	}
	next := strings.TrimLeft(rest, " \t")
	if k <= ts.KindLastReservedWord {
		// A property, or an attribute in JSX.
		return !strings.HasPrefix(next, ":") && !strings.HasPrefix(next, "=")
	}
	// A contextual keyword such as type, from or async stands before what it
	// applies to.
	if next == rest || next == "" {
		return false
	}
	if next[0] == '(' {
		return k == ts.KindAsyncKeyword || k == ts.KindAwaitKeyword || k == ts.KindOfKeyword
	}
	return strings.IndexByte("\"'`{[*_$#", next[0]) >= 0 || next[0] >= 'a' && next[0] <= 'z' || next[0] >= 'A' && next[0] <= 'Z' || next[0] >= 0x80
}
