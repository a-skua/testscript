package extract

import (
	ts "github.com/microsoft/TypeScript/tsc/shim/testscript"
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
			// A field without an initializer still defines a property when an
			// instance is made, unless it is declared or abstract.
			if ts.HasAmbientModifier(n) || n.ModifierFlags()&ts.ModifierFlagsAbstract != 0 {
				return false
			}
			if init := n.Initializer(); init != nil {
				add(n, init)
			} else {
				add(n, n)
			}
		case ts.KindVariableStatement:
			if ts.HasAmbientModifier(n) {
				return false
			}
			// const f = () => {}: like a function's declaration, counted where
			// the body starts, so that it runs when the function is called.
			counted := n
			decls := n.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes
			if len(decls) == 1 {
				if body := functionBody(decls[0].Initializer()); body != nil {
					counted = body
				}
			}
			add(n, counted)
		case ts.KindArrowFunction:
			// An expression body has no statement of its own.
			if b := n.Body(); b != nil && b.Kind != ts.KindBlock {
				add(b, b)
			}
		case ts.KindImportEqualsDecl:
			if ts.HasAmbientModifier(n) || n.IsTypeOnly() {
				return false
			}
			add(n, n)
		case ts.KindClassDeclaration, ts.KindEnumDeclaration, ts.KindModuleDeclaration,
			ts.KindExportAssignment:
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

// functionBody returns the body of a function or arrow function that init is,
// in parentheses or followed by `as` and the like, or nil.
func functionBody(init *ts.Node) *ts.Node {
	if init == nil {
		return nil
	}
	init = ts.SkipOuterExpressions(init, ts.OEKAll)
	if init.Kind != ts.KindArrowFunction && init.Kind != ts.KindFunctionExpression {
		return nil
	}
	return init.Body()
}
