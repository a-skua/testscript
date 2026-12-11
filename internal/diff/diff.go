// Package diff reads which lines a unified diff changes, whatever made it:
// git diff, diff -u, hg diff, svn diff and so on.
package diff

import (
	"sort"
	"strconv"
	"strings"
)

// Lines are the changes to one file, in the lines of its new version.
type Lines struct {
	// Added are the 1-based lines that were added or changed, sorted.
	Added []int
	// Removed are the lines after which lines were removed (0: at the top),
	// sorted.
	Removed []int
}

// Has reports whether line was added or changed.
func (l *Lines) Has(line int) bool {
	if l == nil {
		return false
	}
	i := sort.SearchInts(l.Added, line)
	return i < len(l.Added) && l.Added[i] == line
}

// Touches reports whether anything changed in the lines from first to last:
// a line was added or changed there, or a line between two of them was
// removed.
func (l *Lines) Touches(first, last int) bool {
	if l == nil || last < first {
		return false
	}
	i := sort.SearchInts(l.Added, first)
	if i < len(l.Added) && l.Added[i] <= last {
		return true
	}
	j := sort.SearchInts(l.Removed, first)
	return j < len(l.Removed) && l.Removed[j] < last
}

// File is one file of a diff.
type File struct {
	// Path is the path of the new version as the diff gives it, e.g.
	// "b/src/a.ts".
	Path  string
	Lines Lines
}

// Parse reads the files a unified diff changes. Files that were removed are
// left out. Anything that is not part of a file's header or hunks is
// ignored, so a diff may come with other text, such as a commit message.
func Parse(text string) []File {
	var files []File
	var cur *File
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		l := strings.TrimSuffix(lines[i], "\r")
		switch {
		case strings.HasPrefix(l, "+++ "):
			cur = nil
			p := headerPath(l[4:])
			if p == "" || p == "/dev/null" {
				continue
			}
			files = append(files, File{Path: p})
			cur = &files[len(files)-1]
		case strings.HasPrefix(l, "@@ ") && cur != nil:
			oldCount, newStart, newCount, ok := hunkHeader(l)
			if !ok {
				continue
			}
			n := newStart
			if newCount == 0 {
				// The new range of a hunk that only removes lines is the line
				// before them.
				n++
			}
			for oldCount > 0 || newCount > 0 {
				if i+1 >= len(lines) {
					break
				}
				i++
				h := strings.TrimSuffix(lines[i], "\r")
				switch {
				case h == "" || h[0] == ' ':
					// An empty line is context whose space was trimmed.
					n++
					oldCount--
					newCount--
				case h[0] == '+':
					cur.Lines.Added = append(cur.Lines.Added, n)
					n++
					newCount--
				case h[0] == '-':
					cur.Lines.Removed = append(cur.Lines.Removed, n-1)
					oldCount--
				case h[0] == '\\':
					// "\ No newline at end of file"
				default:
					oldCount, newCount = 0, 0
					i--
				}
			}
		}
	}
	for i := range files {
		files[i].Lines.Added = unique(files[i].Lines.Added)
		files[i].Lines.Removed = unique(files[i].Lines.Removed)
	}
	return files
}

// headerPath returns the path of a "+++ " line without the timestamp or
// note that follows a tab.
func headerPath(s string) string {
	if strings.HasPrefix(s, `"`) {
		// git quotes paths with unusual characters, as C strings.
		if end := closingQuote(s); end > 0 {
			if p, err := strconv.Unquote(s[:end+1]); err == nil {
				return p
			}
		}
	}
	if i := strings.IndexByte(s, '\t'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimRight(s, " ")
}

func closingQuote(s string) int {
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return i
		}
	}
	return -1
}

// hunkHeader reads "@@ -a,b +c,d @@". A count left out is 1.
func hunkHeader(l string) (oldCount, newStart, newCount int, ok bool) {
	f := strings.Fields(l)
	if len(f) < 4 || f[3] != "@@" || !strings.HasPrefix(f[1], "-") || !strings.HasPrefix(f[2], "+") {
		return 0, 0, 0, false
	}
	_, oldCount, ok1 := hunkRange(f[1][1:])
	newStart, newCount, ok2 := hunkRange(f[2][1:])
	return oldCount, newStart, newCount, ok1 && ok2
}

func hunkRange(s string) (start, count int, ok bool) {
	a, b, hasCount := strings.Cut(s, ",")
	start, err := strconv.Atoi(a)
	if err != nil {
		return 0, 0, false
	}
	count = 1
	if hasCount {
		if count, err = strconv.Atoi(b); err != nil {
			return 0, 0, false
		}
	}
	return start, count, true
}

func unique(xs []int) []int {
	sort.Ints(xs)
	out := xs[:0]
	for i, x := range xs {
		if i == 0 || x != xs[i-1] {
			out = append(out, x)
		}
	}
	return out
}

// Match finds the changes to each of the given absolute, slash-separated
// paths. The paths in a diff are relative to wherever it was made, and may
// have a prefix such as "a/" and "b/", so a path matches the end of a file's
// path, as a whole or, when the whole matches no file, without its first
// component. The longest match wins.
func Match(files []File, paths []string) map[string]*Lines {
	out := map[string]*Lines{}
	best := map[string]int{}
	for i := range files {
		f := &files[i]
		p := strings.TrimPrefix(f.Path, "./")
		matched := match(f, p, paths, out, best)
		if !matched {
			if _, rest, ok := strings.Cut(p, "/"); ok {
				match(f, rest, paths, out, best)
			}
		}
	}
	return out
}

func match(f *File, p string, paths []string, out map[string]*Lines, best map[string]int) bool {
	if p == "" {
		return false
	}
	matched := false
	for _, path := range paths {
		if path != p && !strings.HasSuffix(path, "/"+p) {
			continue
		}
		matched = true
		if len(p) > best[path] {
			best[path] = len(p)
			out[path] = &f.Lines
		}
	}
	return matched
}
