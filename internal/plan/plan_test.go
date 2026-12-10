package plan

import (
	"strings"
	"testing"
)

const src = `/**
 * Adds.
 *
 * ` + "```test" + `
 * (1, 2): 3
 * (1 2): 3
 * ` + "```" + `
 *
 * ` + "```ts" + `
 * import { add } from "./math.ts";
 * console.log(add(1, 2));
 * ` + "```" + `
 *
 * ` + "```ts ignore" + `
 * nope
 * ` + "```" + `
 */
export function add(a: number, b: number): number { return a + b; }
export interface Opts {}
`

func TestBuild(t *testing.T) {
	p := Build([]Input{{Path: "/w/math.ts", Text: src}})
	if len(p.Files) != 1 || len(p.Files[0].Symbols) != 1 {
		t.Fatalf("files = %#v", p.Files)
	}
	if len(p.Jobs) != 2 {
		t.Fatalf("jobs = %#v", p.Jobs)
	}

	cases := p.Jobs[0]
	if cases.Kind != "cases" || cases.Dir != "/w" || cases.Ext != ".ts" || cases.Line != 5 {
		t.Errorf("cases job = %+v", cases)
	}
	if !strings.Contains(cases.Code, `import { type Opts, add } from "./math.ts";`) {
		t.Errorf("cases job does not import the module:\n%s", cases.Code)
	}
	if !strings.Contains(cases.Code, "run: () => add(1, 2\n)") {
		t.Errorf("cases job does not call add:\n%s", cases.Code)
	}
	blocks := p.Files[0].Symbols[0].Doc.Description
	test := blocks[1]
	if len(test.Cases) != 1 || len(test.CaseErrors) != 1 || test.CaseErrors[0].Line != 1 {
		t.Errorf("a case with a syntax error must become a case error: %+v", test)
	}
	// The generated call line maps back to the case's line.
	codeLines := strings.Split(cases.Code, "\n")
	for i, l := range codeLines {
		if strings.Contains(l, "run: () => add(1, 2") && cases.Lines[i] != 5 {
			t.Errorf("line %d maps to %d, want 5", i+1, cases.Lines[i])
		}
	}

	snippet := p.Jobs[1]
	// add is imported by the snippet itself, so only Opts is added.
	if !strings.HasPrefix(snippet.Code, "// @ts-ignore: unused imports\n"+`import { type Opts } from "./math.ts";`+"\n"+`import { add } from "./math.ts";`) {
		t.Errorf("snippet code:\n%s", snippet.Code)
	}
	if snippet.Lines[2] != 10 || snippet.Lines[3] != 11 {
		t.Errorf("snippet lines = %v", snippet.Lines)
	}

	ignored := blocks[len(blocks)-1]
	if ignored.Skip != "ignore" || ignored.Job != "" {
		t.Errorf("ignored block = %+v", ignored)
	}
}

func TestImportSpecifier(t *testing.T) {
	p := Build([]Input{{Path: "/w/a#b?c%20日本.ts", Text: src}})
	if want := `from "./a%23b%3Fc%2520日本.ts";`; !strings.Contains(p.Jobs[0].Code, want) {
		t.Errorf("program lacks %s:\n%s", want, p.Jobs[0].Code)
	}
}
