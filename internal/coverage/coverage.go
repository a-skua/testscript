// Package coverage turns what the runtimes record about the code the examples
// ran into the number of runs of each line of the documented files.
//
// Deno's own `deno coverage --lcov` does this for Deno, from the code it
// emitted and its source maps. Node.js only records V8's ranges, whose
// offsets are those of the source after the types were removed: Node.js
// replaces the types with spaces, so they are the offsets of the file itself.
// Each statement then counts the runs of the innermost range it starts in.
package coverage

import (
	"bufio"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/a-skua/testscript/internal/extract"
)

// Input is what the host collected while the examples ran.
type Input struct {
	// LCOV is the output of `deno coverage --lcov`.
	LCOV string `json:"lcov,omitempty"`
	// V8 is what Node.js wrote to NODE_V8_COVERAGE, by documented file.
	V8 []V8File `json:"v8,omitempty"`
}

// V8File is the V8 coverage of one documented file.
type V8File struct {
	// Path is the absolute, slash-separated path of the file.
	Path string `json:"path"`
	// Text is the file's source.
	Text string `json:"text"`
	// Runs has the ranges of each process that loaded the file: those of all
	// its functions, outer ones before the ones in them.
	Runs [][]Range `json:"runs"`
}

// Range is a V8 coverage range. Offsets are in UTF-16 code units.
type Range struct {
	Start int `json:"start"`
	End   int `json:"end"`
	Count int `json:"count"`
}

// Lines is the number of runs of each line that has code, by 1-based line.
type Lines map[int]int

// Files returns the lines of each file in the input, by path.
func Files(in Input) (map[string]Lines, error) {
	out := ParseLCOV(in.LCOV)
	for _, f := range in.V8 {
		lines, err := FromV8(f)
		if err != nil {
			return nil, err
		}
		if out[f.Path] == nil {
			out[f.Path] = Lines{}
		}
		for l, n := range lines {
			out[f.Path][l] += n
		}
	}
	return out, nil
}

// ParseLCOV reads the DA records of an lcov file. Records of the same file
// add up.
func ParseLCOV(text string) map[string]Lines {
	out := map[string]Lines{}
	var cur Lines
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(line, "SF:"):
			path := line[len("SF:"):]
			if out[path] == nil {
				out[path] = Lines{}
			}
			cur = out[path]
		case strings.HasPrefix(line, "DA:") && cur != nil:
			fields := strings.Split(line[len("DA:"):], ",")
			if len(fields) < 2 {
				continue
			}
			l, err1 := strconv.Atoi(fields[0])
			n, err2 := strconv.Atoi(fields[1])
			if err1 != nil || err2 != nil || l < 1 {
				continue
			}
			cur[l] += max(n, 0)
		case line == "end_of_record":
			cur = nil
		}
	}
	return out
}

// FromV8 returns the lines of a file from its V8 ranges.
func FromV8(f V8File) (Lines, error) {
	stmts, err := extract.Statements(f.Path, f.Text)
	if err != nil {
		return nil, fmt.Errorf("coverage of %s: %w", f.Path, err)
	}
	offsets := byteOffsets(f.Text)
	toByte := func(u int) int {
		if u >= len(offsets) {
			return len(f.Text)
		}
		return offsets[max(u, 0)]
	}
	lines := Lines{}
	for _, s := range stmts {
		if _, ok := lines[s.Line]; !ok {
			lines[s.Line] = 0
		}
	}
	for _, run := range f.Runs {
		ranges := make([]Range, len(run))
		for i, r := range run {
			ranges[i] = Range{Start: toByte(r.Start), End: toByte(r.End), Count: r.Count}
		}
		counts := map[int]int{}
		for _, s := range stmts {
			n := innermost(ranges, s.Pos)
			// A line runs as often as the statement on it that ran most.
			if c, ok := counts[s.Line]; !ok || n > c {
				counts[s.Line] = n
			}
		}
		for l, n := range counts {
			lines[l] += n
		}
	}
	return lines, nil
}

// innermost returns the count of the smallest range containing pos, or 0
// when none does. Of two equal ones, the later wins: V8 lists a function's
// block ranges after the function's own.
func innermost(ranges []Range, pos int) int {
	count, size := 0, -1
	for _, r := range ranges {
		if r.Start <= pos && pos < r.End && (size < 0 || r.End-r.Start <= size) {
			count, size = r.Count, r.End-r.Start
		}
	}
	return count
}

// byteOffsets maps each UTF-16 offset of text, and the end, to its byte
// offset.
func byteOffsets(text string) []int {
	out := make([]int, 0, len(text)+1)
	for i, r := range text {
		out = append(out, i)
		if r >= 0x10000 {
			out = append(out, i) // the second unit of a surrogate pair
		}
	}
	return append(out, len(text))
}

// Stats counts the lines with code of a file or a part of it.
type Stats struct {
	// Lines is how many lines have code.
	Lines int `json:"lines"`
	// Covered is how many of them ran.
	Covered int `json:"covered"`
	// NotRun are the lines with code that did not run, in order.
	NotRun []int `json:"notRun,omitempty"`
}

// Between returns the stats of the lines from first to last; all of them when
// last is 0.
func (l Lines) Between(first, last int) Stats {
	var s Stats
	for line, n := range l {
		if line < first || (last > 0 && line > last) {
			continue
		}
		s.Lines++
		if n > 0 {
			s.Covered++
		} else {
			s.NotRun = append(s.NotRun, line)
		}
	}
	sort.Ints(s.NotRun)
	return s
}

// Add adds the counts of o; NotRun is not kept.
func (s Stats) Add(o Stats) Stats {
	return Stats{Lines: s.Lines + o.Lines, Covered: s.Covered + o.Covered}
}

// Percent is the share of lines that ran, rounded down, so that 100 means
// every line.
func (s Stats) Percent() int {
	if s.Lines == 0 {
		return 0
	}
	return s.Covered * 100 / s.Lines
}

// Spans writes lines as ranges, such as "3, 5–7".
func Spans(lines []int) string {
	var b strings.Builder
	for i := 0; i < len(lines); {
		j := i
		for j+1 < len(lines) && lines[j+1] == lines[j]+1 {
			j++
		}
		if b.Len() > 0 {
			b.WriteString(", ")
		}
		b.WriteString(strconv.Itoa(lines[i]))
		if j > i {
			b.WriteString("–" + strconv.Itoa(lines[j]))
		}
		i = j + 1
	}
	return b.String()
}
