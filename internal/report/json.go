package report

import (
	"encoding/json"
	"sort"

	"github.com/a-skua/testscript/internal/coverage"
)

// JSONVersion is the version of the JSON report's shape. It changes only
// when a field is removed or changes meaning.
const JSONVersion = 2

// jsonReport is the JSON report: the outcome of every runnable code block,
// without the rendered documentation.
type jsonReport struct {
	Version int     `json:"version"`
	Meta    Meta    `json:"meta"`
	Status  string  `json:"status"`
	Summary Summary `json:"summary"`
	// Coverage is set when coverage was measured.
	Coverage *coverage.Stats `json:"coverage,omitempty"`
	Files    []jsonFile      `json:"files"`
	Failures []Failure       `json:"failures"`
}

type jsonFile struct {
	// Path is relative to Meta.Root when the file is inside it.
	Path   string `json:"path"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
	// Changed is set when the diff given changes the file.
	Changed bool `json:"changed,omitempty"`
	// Coverage is set when an example loaded the file and coverage was
	// measured.
	Coverage *coverage.Stats `json:"coverage,omitempty"`
	Blocks   []jsonBlock     `json:"blocks"`
}

type jsonBlock struct {
	// Symbol is the documented declaration, "(module)" or "(document)".
	Symbol string `json:"symbol"`
	// Line is the 1-based line of the block's first content line.
	Line       int             `json:"line"`
	Lang       string          `json:"lang"`
	Info       string          `json:"info"`
	Code       string          `json:"code"`
	Status     string          `json:"status"`
	Error      string          `json:"error,omitempty"`
	Stdout     string          `json:"stdout,omitempty"`
	Stderr     string          `json:"stderr,omitempty"`
	DurationMs float64         `json:"durationMs,omitempty"`
	Cases      []jsonCase      `json:"cases,omitempty"`
	CaseErrors []jsonCaseError `json:"caseErrors,omitempty"`
	// Changed is set when the diff given changes the block.
	Changed bool `json:"changed,omitempty"`
}

type jsonCase struct {
	// Line is the 1-based line of the case in the file.
	Line     int    `json:"line"`
	Call     string `json:"call"`
	Expected string `json:"expected"`
	Actual   string `json:"actual,omitempty"`
	Error    string `json:"error,omitempty"`
	Status   string `json:"status"`
	Changed  bool   `json:"changed,omitempty"`
}

type jsonCaseError struct {
	// Line is the 1-based line of the case in the file.
	Line    int    `json:"line"`
	Source  string `json:"source"`
	Message string `json:"message"`
}

func writeJSON(p pageView, fails []Failure) (string, error) {
	out := jsonReport{
		Version:  JSONVersion,
		Meta:     p.Meta,
		Status:   p.Status,
		Summary:  p.Summary,
		Coverage: p.Coverage,
		Files:    []jsonFile{},
		Failures: fails,
	}
	for _, f := range p.Files {
		jf := jsonFile{Path: f.Path, Status: f.Status, Error: f.Error, Changed: f.Changed, Coverage: f.Coverage, Blocks: []jsonBlock{}}
		if f.Doc != nil {
			jf.Blocks = appendDocBlocks(jf.Blocks, docSymbol(f.Markdown), *f.Doc)
		}
		for _, s := range f.Symbols {
			jf.Blocks = appendDocBlocks(jf.Blocks, s.Name, s.Doc)
		}
		sort.SliceStable(jf.Blocks, func(i, j int) bool { return jf.Blocks[i].Line < jf.Blocks[j].Line })
		out.Files = append(out.Files, jf)
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b) + "\n", nil
}

func appendDocBlocks(out []jsonBlock, symbol string, d docView) []jsonBlock {
	out = appendBlocks(out, symbol, d.Description)
	for _, tags := range [][]tagView{d.Params, d.Returns, d.Examples, d.Other} {
		for _, t := range tags {
			out = appendBlocks(out, symbol, t.Blocks)
		}
	}
	return out
}

// appendBlocks appends the blocks that run (or were meant to run).
func appendBlocks(out []jsonBlock, symbol string, bs []blockView) []jsonBlock {
	for _, b := range bs {
		if !b.IsCode || b.Status == none {
			continue
		}
		jb := jsonBlock{
			Symbol:     symbol,
			Line:       b.Line,
			Lang:       b.Lang,
			Info:       b.Info,
			Code:       b.Code,
			Status:     b.Status,
			Error:      b.Error,
			Stdout:     b.Stdout,
			Stderr:     b.Stderr,
			DurationMs: b.DurationMs,
			Changed:    b.Changed,
		}
		for _, c := range b.Cases {
			jb.Cases = append(jb.Cases, jsonCase{
				Line:     b.Line + c.Line,
				Call:     c.Call,
				Expected: c.Expected,
				Actual:   c.Actual,
				Error:    c.Error,
				Status:   c.Status,
				Changed:  c.Changed,
			})
		}
		for _, e := range b.CaseErrors {
			jb.CaseErrors = append(jb.CaseErrors, jsonCaseError{Line: b.Line + e.Line, Source: e.Source, Message: e.Message})
		}
		out = append(out, jb)
	}
	return out
}
