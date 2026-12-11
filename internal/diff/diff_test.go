package diff

import (
	"reflect"
	"testing"
)

const gitDiff = `commit message lines are ignored
diff --git a/src/a.ts b/src/a.ts
index 1111111..2222222 100644
--- a/src/a.ts
+++ b/src/a.ts
@@ -1,4 +1,5 @@
 one
-two
+TWO
+three
 four

@@ -10,3 +11,2 @@ function f() {
 ten
-eleven
 twelve
diff --git a/gone.ts b/gone.ts
deleted file mode 100644
--- a/gone.ts
+++ /dev/null
@@ -1 +0,0 @@
-x
diff --git a/new.ts b/new.ts
new file mode 100644
--- /dev/null
+++ b/new.ts
@@ -0,0 +1,2 @@
+a
+b
\ No newline at end of file
diff --git "a/sp ace.ts" "b/sp ace.ts"
--- "a/sp ace.ts"
+++ "b/sp ace.ts"
@@ -3,2 +2,0 @@
-x
-y
`

func TestParseGit(t *testing.T) {
	got := Parse(gitDiff)
	want := []File{
		{Path: "b/src/a.ts", Lines: Lines{Added: []int{2, 3}, Removed: []int{1, 11}}},
		{Path: "b/new.ts", Lines: Lines{Added: []int{1, 2}}},
		{Path: "b/sp ace.ts", Lines: Lines{Removed: []int{2}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Parse() =\n%+v\nwant\n%+v", got, want)
	}
}

func TestParseDiffU(t *testing.T) {
	// diff -u, with timestamps after a tab and no prefix.
	got := Parse("--- src/a.ts\t2026-12-11 10:00:00.000000000 +0900\n+++ src/a.ts\t2026-12-11 10:01:00.000000000 +0900\n@@ -2 +2 @@\n-b\n+B\n")
	want := []File{{Path: "src/a.ts", Lines: Lines{Added: []int{2}, Removed: []int{1}}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Parse() = %+v, want %+v", got, want)
	}
}

func TestTouches(t *testing.T) {
	l := &Lines{Added: []int{5}, Removed: []int{9}}
	for _, tt := range []struct {
		first, last int
		want        bool
	}{
		{1, 4, false},
		{5, 5, true},
		{1, 10, true},
		{6, 9, false},   // removed after the last line
		{9, 10, true},   // removed between 9 and 10
		{10, 12, false}, // removed before the first line
	} {
		if got := l.Touches(tt.first, tt.last); got != tt.want {
			t.Errorf("Touches(%d, %d) = %v, want %v", tt.first, tt.last, got, tt.want)
		}
	}
	if (*Lines)(nil).Touches(1, 10) || (*Lines)(nil).Has(1) {
		t.Error("nil Lines touch something")
	}
}

func TestMatch(t *testing.T) {
	files := []File{
		{Path: "b/src/a.ts"},
		{Path: "a.ts"},
		{Path: "lib/b.ts"},
		{Path: "./c.ts"},
	}
	got := Match(files, []string{"/r/src/a.ts", "/r/a.ts", "/r/lib/b.ts", "/r/b.ts", "/r/x/c.ts"})
	want := map[string]*Lines{
		"/r/src/a.ts": &files[0].Lines, // "b/" dropped, longer than "a.ts"
		"/r/a.ts":     &files[1].Lines,
		"/r/lib/b.ts": &files[2].Lines, // "lib/b.ts" matched as a whole: "b.ts" is not tried
		"/r/x/c.ts":   &files[3].Lines,
	}
	if len(got) != len(want) {
		t.Errorf("Match() = %v", got)
	}
	for p, l := range want {
		if got[p] != l {
			t.Errorf("Match()[%s] = %p, want %p", p, got[p], l)
		}
	}
}
