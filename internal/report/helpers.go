package report

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/a-skua/testscript/internal/plan"
	"github.com/a-skua/testscript/internal/testblock"
)

type caseResult struct {
	Line   int    `json:"line"`
	Pass   bool   `json:"pass"`
	Actual string `json:"actual"`
	Error  string `json:"error"`
}

// splitResults removes the result line a "cases" job prints from its stdout
// and decodes it. The tested code may have left an unfinished line before it.
func splitResults(stdout string) (string, []caseResult) {
	var kept []string
	var results []caseResult
	for _, l := range strings.SplitAfter(stdout, "\n") {
		if before, rest, ok := strings.Cut(l, plan.ResultMarker); ok {
			kept = append(kept, before)
			var rs []caseResult
			if json.Unmarshal([]byte(strings.TrimSpace(rest)), &rs) == nil {
				results = append(results, rs...)
			}
			continue
		}
		kept = append(kept, l)
	}
	return strings.Join(kept, ""), results
}

// firstLine returns the first meaningful line of stderr, or the fallback.
//
// Node.js starts the report of an uncaught error with where it was thrown:
//
//	math.ts:12
//	throw new Error("boom");
//	      ^
//
//	Error: boom
//
// Such a header is skipped, so that the message is "Error: boom".
func firstLine(stderr, fallback string, args ...any) string {
	lines := strings.Split(stderr, "\n")
	for i := 0; i < len(lines); i++ {
		l := strings.TrimSpace(lines[i])
		if l == "" || strings.HasPrefix(l, "Check ") || strings.HasPrefix(l, "Download ") {
			continue
		}
		if isLocation(l) && i+2 < len(lines) && isCaret(lines[i+2]) {
			i += 2
			continue
		}
		return l
	}
	return fmt.Sprintf(fallback, args...)
}

// isLocation reports whether l is only a location such as "math.ts:12".
// Messages of Deno and tsc (which also show a caret) contain ": ".
func isLocation(l string) bool {
	i := strings.LastIndexByte(l, ':')
	if i <= 0 || i == len(l)-1 || strings.Contains(l, ": ") {
		return false
	}
	_, err := strconv.Atoi(l[i+1:])
	return err == nil
}

// isCaret reports whether l only points at a column with ^ characters.
func isCaret(l string) bool {
	t := strings.TrimSpace(l)
	return t != "" && strings.Trim(t, "^") == ""
}

func caseFailureMessage(cases []caseView, errs []testblock.Error) string {
	for _, c := range cases {
		if c.Status != pass {
			switch {
			case c.Error != "" && c.Actual != "":
				return fmt.Sprintf("%s: %s %s", c.Call, c.Error, c.Actual)
			case c.Error != "":
				return fmt.Sprintf("%s: %s", c.Call, firstLine(c.Error, "error"))
			default:
				return fmt.Sprintf("%s: expected %s, got %s", c.Call, c.Expected, c.Actual)
			}
		}
	}
	if len(errs) > 0 {
		return errs[0].Error()
	}
	return "failed"
}

func itoa(i int) string { return strconv.Itoa(i) }
