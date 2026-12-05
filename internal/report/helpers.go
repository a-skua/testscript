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
// and decodes it.
func splitResults(stdout string) (string, []caseResult) {
	var kept []string
	var results []caseResult
	for _, l := range strings.SplitAfter(stdout, "\n") {
		if rest, ok := strings.CutPrefix(l, plan.ResultMarker); ok {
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
func firstLine(stderr, fallback string, args ...any) string {
	for _, l := range strings.Split(stderr, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "Check ") || strings.HasPrefix(l, "Download ") {
			continue
		}
		return l
	}
	return fmt.Sprintf(fallback, args...)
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
