package extract

import (
	"strings"

	ts "github.com/microsoft/typescript-go/shim/testscript"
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
// order. The code need not be valid: what makes no sense is left out.
func Tokens(code string) (tokens []Token) {
	defer func() {
		if recover() != nil {
			tokens = nil
		}
	}()
	s := ts.NewScanner()
	s.SetText(code)
	add := func(kind string, start, end int) {
		tokens = append(tokens, Token{Kind: kind, Start: start, End: end})
	}
	prev := ts.KindUnknown
	// The number of open braces in each template substitution we are in.
	var braces []int
	for {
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
			if !endsOperand(prev) {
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

// endsOperand reports whether a slash after a token of this kind divides,
// rather than starting a regular expression.
func endsOperand(k ts.Kind) bool {
	switch k {
	case ts.KindCloseParenToken, ts.KindCloseBracketToken, ts.KindCloseBraceToken,
		ts.KindIdentifier, ts.KindPrivateIdentifier, ts.KindTemplateTail,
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
		return !strings.HasPrefix(next, ":")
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
