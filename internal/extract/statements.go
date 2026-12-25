package extract

import (
	ts "github.com/microsoft/typescript-go/shim/testscript"
)

// Statement is a statement that runs, for line coverage.
type Statement struct {
	// Line is the 1-based line of the statement's first token.
	Line int
	// Pos is the byte offset whose innermost V8 coverage range counts how
	// often the statement ran. For a function, it is where the body starts,
	// as the declaration itself runs whether the function is called or not.
	Pos int
}

// Statements returns the statements of a JavaScript or TypeScript file that
// run, in the order of the file. What only exists for the type checker, such
// as interfaces, type aliases, overloads, `declare` and type-only imports, is
// left out.
func Statements(path, text string) ([]Statement, error) {
	f, err := parse(path, text)
	if err != nil {
		return nil, err
	}
	var out []Statement
	add := func(n, counted *ts.Node) {
		out = append(out, Statement{Line: f.line(f.start(n)), Pos: f.start(counted)})
	}
	var visit func(n *ts.Node) bool
	visit = func(n *ts.Node) bool {
		switch n.Kind {
		case ts.KindInterfaceDeclaration, ts.KindTypeAliasDeclaration:
			return false
		case ts.KindImportDeclaration, ts.KindExportDeclaration:
			if !ts.IsExclusivelyTypeOnlyImportOrExport(n) {
				add(n, n)
			}
			return false
		case ts.KindBlock, ts.KindEmptyStatement, ts.KindNotEmittedStatement:
			// A block's statements count, not the block.
		case ts.KindFunctionDeclaration, ts.KindMethodDeclaration, ts.KindConstructor,
			ts.KindGetAccessor, ts.KindSetAccessor, ts.KindClassStaticBlock:
			if ts.HasAmbientModifier(n) || n.Body() == nil {
				return false // an overload, abstract or declared
			}
			add(n, n.Body())
		case ts.KindPropertyDeclaration:
			if ts.HasAmbientModifier(n) || n.Initializer() == nil {
				return false
			}
			add(n, n.Initializer())
		case ts.KindClassDeclaration, ts.KindEnumDeclaration, ts.KindModuleDeclaration,
			ts.KindVariableStatement, ts.KindImportEqualsDecl, ts.KindExportAssignment:
			if ts.HasAmbientModifier(n) {
				return false
			}
			add(n, n)
		default:
			if ts.IsStatementButNotDeclaration(n) {
				add(n, n)
			}
		}
		return n.ForEachChild(visit)
	}
	for _, n := range f.sf.Statements.Nodes {
		visit(n)
	}
	return out, nil
}
