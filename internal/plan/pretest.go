package plan

import (
	"fmt"
	"sort"
	"strings"

	"github.com/a-skua/testscript/internal/extract"
	"github.com/a-skua/testscript/internal/jsdoc"
)

// targetImportName is the local name of an export the cases call when a
// pretest block declares its name. A number follows it for the second one on.
const targetImportName = "__testscript_target"

// setup is the code of the pretest blocks that apply to a test block.
type setup struct {
	blocks []setupBlock
	// declared maps the names the blocks declare to the line of the block.
	declared map[string]int
	// used is set when there is a test block to run the code for, even an
	// ignored one.
	used bool
	// err is why the blocks cannot run, if they cannot.
	err string
}

type setupBlock struct {
	text string
	// line is the 1-based line of the block's first content line in the
	// documented file.
	line int
}

func isPretest(b jsdoc.Block) bool {
	_, ok := runnable[b.Lang]
	return ok && b.Lang != "test" && b.HasAttr("pretest")
}

// with returns s followed by the pretest blocks of c.
func (s setup) with(c jsdoc.Comment, docLine int) setup {
	out := setup{
		blocks:   append([]setupBlock{}, s.blocks...),
		declared: map[string]int{},
		used:     hasTest(c),
		err:      s.err,
	}
	for name, line := range s.declared {
		out.declared[name] = line
	}
	eachCode(c, func(b jsdoc.Block) {
		if isPretest(b) && !b.HasAttr("ignore") && !isJSX(b.Lang) {
			out.add(setupBlock{text: b.Text, line: docLine + b.Line})
		}
	})
	return out
}

func (s *setup) add(b setupBlock) {
	s.blocks = append(s.blocks, b)
	if s.err != "" {
		return
	}
	// Whatever its language, the code becomes part of a TypeScript program.
	const file = "/__testscript_pretest.ts"
	if line, msg := extract.FirstSyntaxError(file, b.text); msg != "" {
		s.err = fmt.Sprintf("pretest block, line %d: %s", b.line+line, msg)
		return
	}
	names, err := extract.DeclaredNames(file, b.text)
	if err != nil {
		s.err = fmt.Sprintf("pretest block, line %d: %s", b.line, err)
		return
	}
	for _, name := range sortedNames(names) {
		if line, ok := s.declared[name]; ok {
			s.err = fmt.Sprintf("pretest block, line %d: %s is already declared by the pretest block at line %d", b.line, name, line)
			return
		}
		s.declared[name] = b.line
	}
}

// markUsed returns code that uses every declared name, only in types: a test
// block need not use all of them, which noUnusedLocals would reject.
func (s setup) markUsed() string {
	if len(s.declared) == 0 {
		return ""
	}
	var uses []string
	for _, name := range sortedNames(s.declared) {
		// One of them is an error unless the name is both a value and a type.
		uses = append(uses, "typeof "+name, name)
	}
	return "// @ts-ignore: not all are values, or types\ntype __testscript_used = [" + strings.Join(uses, ", ") + "];\n"
}

// pretest checks a pretest block on its own. It is no job: it runs as part of
// the test blocks it applies to, which also report its errors.
func pretest(blk *Block, used bool) {
	switch {
	case isJSX(blk.Lang):
		blk.Error = "a pretest block must be ts or js, not " + blk.Lang
	case !used:
		blk.Error = "no test block uses this pretest block"
	}
}

func isJSX(lang string) bool { return lang == "tsx" || lang == "jsx" }

func hasTest(c jsdoc.Comment) bool {
	found := false
	eachCode(c, func(b jsdoc.Block) { found = found || b.Lang == "test" })
	return found
}

// eachCode calls fn for the code blocks of c, in the order written.
func eachCode(c jsdoc.Comment, fn func(jsdoc.Block)) {
	sections := []jsdoc.Section{c.Description}
	for _, t := range c.Tags {
		sections = append(sections, t.Body)
	}
	for _, sec := range sections {
		for _, b := range sec.Blocks {
			if b.Kind == "code" {
				fn(b)
			}
		}
	}
}

func sortedNames[V any](m map[string]V) []string {
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
