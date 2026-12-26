// Package extract reads a JavaScript/TypeScript module with the TypeScript 7
// parser (the Go port of tsc) and returns its documented declarations, their
// JSDoc comments, and the names the module exports.
package extract

import (
	"fmt"
	"sort"
	"strings"

	ts "github.com/microsoft/TypeScript/tsc/shim/testscript"

	"github.com/a-skua/testscript/internal/jsdoc"
)

// Module is what testscript needs to know about one source file.
type Module struct {
	Path string `json:"path"`
	// Doc is the file's @module comment, if any.
	Doc     *jsdoc.Comment `json:"doc,omitempty"`
	DocLine int            `json:"docLine,omitempty"`
	Symbols []Symbol       `json:"symbols"`
	// Exports are the named exports, sorted by name.
	Exports []Export `json:"exports"`
	// HasDefault is set when the module has a default export.
	HasDefault bool `json:"hasDefault,omitempty"`
}

// Export is one named export.
type Export struct {
	Name string `json:"name"`
	// Type is set when the export exists only at the type level.
	Type bool `json:"type,omitempty"`
}

// Symbol is a declaration with a JSDoc comment.
type Symbol struct {
	// Name is the display name: foo, Point, Point.origin, Point#norm.
	Name string `json:"name"`
	// Kind is function, class, method, property, constructor, getter,
	// setter, interface, type, enum, namespace or variable.
	Kind      string `json:"kind"`
	Exported  bool   `json:"exported"`
	Signature string `json:"signature"`
	// Line is the 1-based line of the declaration.
	Line int `json:"line"`
	// DocLine is the 1-based line where the JSDoc comment starts.
	DocLine int `json:"docLine"`
	// EndLine is the 1-based line where the declaration ends.
	EndLine int           `json:"endLine"`
	Doc     jsdoc.Comment `json:"doc"`
	// Call is the expression that calls this symbol from a module that
	// imported the documented module's exports by name, e.g. "add" or
	// "Point.origin". Empty when a ```test block cannot target it.
	Call string `json:"call,omitempty"`
	// CallError explains why Call is empty.
	CallError string `json:"callError,omitempty"`
	// CallDefault is set when Call refers to the default export, which the
	// generated test must import under that name.
	CallDefault bool `json:"callDefault,omitempty"`
}

// DefaultImportName is the local name test code imports a default export as.
const DefaultImportName = "__testscript_default"

type file struct {
	path  string
	text  string
	sf    *ts.SourceFile
	lines []int // offsets of line starts
}

func parse(path, text string) (f *file, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("parse %s: %v", path, r)
		}
	}()
	sf := ts.ParseSourceFile(ts.SourceFileParseOptions{
		// The parser only reads the extension. It never resolves the path.
		FileName: ts.RootedFilePath(path),
	}, text, scriptKind(path))
	f = &file{path: path, text: text, sf: sf, lines: []int{0}}
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			f.lines = append(f.lines, i+1)
		}
	}
	return f, nil
}

func scriptKind(path string) ts.ScriptKind {
	switch {
	case strings.HasSuffix(path, ".tsx"):
		return ts.ScriptKindTSX
	case strings.HasSuffix(path, ".jsx"):
		return ts.ScriptKindJSX
	case strings.HasSuffix(path, ".js"), strings.HasSuffix(path, ".mjs"), strings.HasSuffix(path, ".cjs"):
		return ts.ScriptKindJS
	}
	return ts.ScriptKindTS
}

// line returns the 1-based line of the offset.
func (f *file) line(pos int) int {
	return sort.Search(len(f.lines), func(i int) bool { return f.lines[i] > pos })
}

func (f *file) start(n *ts.Node) int {
	return ts.SkipTrivia(f.text, n.Pos())
}

func (f *file) slice(from, to int) string {
	return strings.TrimSpace(f.text[from:to])
}

// blockComments returns the /* */ comments in text[from:to], which must
// contain only trivia.
func blockComments(text string, from, to int) [][2]int {
	var out [][2]int
	for i := from; i < to; {
		switch {
		case strings.HasPrefix(text[i:], "//"):
			j := strings.IndexByte(text[i:to], '\n')
			if j < 0 {
				return out
			}
			i += j + 1
		case strings.HasPrefix(text[i:], "/*"):
			j := strings.Index(text[i+2:to], "*/")
			if j < 0 {
				return out
			}
			end := i + 2 + j + 2
			out = append(out, [2]int{i, end})
			i = end
		default:
			i++
		}
	}
	return out
}

// docComment returns the last /** */ comment between the end of the
// previous token and n that is not a @module comment.
//
// TypeScript's GetLeadingCommentRanges treats a comment on the same line as
// the previous token as a trailing comment of that token, which would miss
// e.g. "class C { /** doc */ m() {} }", so the trivia is scanned here.
func (f *file) docComment(n *ts.Node) (string, int, bool) {
	var raw string
	pos := -1
	for _, c := range blockComments(f.text, n.Pos(), f.start(n)) {
		t := f.text[c[0]:c[1]]
		if !strings.HasPrefix(t, "/**") || t == "/**/" || isModuleDoc(t) {
			continue
		}
		raw, pos = t, c[0]
	}
	if pos < 0 {
		return "", 0, false
	}
	return raw, pos, true
}

func isModuleDoc(raw string) bool {
	for _, tag := range jsdoc.Parse(raw).Tags {
		if tag.Name == "module" || tag.Name == "file" || tag.Name == "fileoverview" {
			return true
		}
	}
	return false
}

// Parse extracts the documented declarations of a module.
func Parse(path, text string) (*Module, error) {
	f, err := parse(path, text)
	if err != nil {
		return nil, err
	}
	m := &Module{Path: path, Symbols: []Symbol{}}
	stmts := f.sf.Statements.Nodes

	// The @module comment is one of the comments at the top of the file.
	top := len(text)
	if len(stmts) > 0 {
		top = f.start(stmts[0])
	}
	for _, c := range blockComments(text, 0, top) {
		t := text[c[0]:c[1]]
		if strings.HasPrefix(t, "/**") && isModuleDoc(t) {
			doc := jsdoc.Parse(t)
			m.Doc = &doc
			m.DocLine = f.line(c[0])
			break
		}
	}

	exports := map[string]bool{} // name -> type only
	local := collectLocalExports(stmts)
	for _, s := range stmts {
		flags := s.ModifierFlags()
		exported := flags&ts.ModifierFlagsExport != 0
		isDefault := exported && flags&ts.ModifierFlagsDefault != 0
		if isDefault {
			m.HasDefault = true
		}

		switch s.Kind {
		case ts.KindExportDeclaration:
			if collectExportDeclaration(s, exports, local.values) {
				m.HasDefault = true
			}
			continue
		case ts.KindExportAssignment:
			m.HasDefault = true
			continue
		case ts.KindVariableStatement:
			decls := s.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes
			raw, docPos, hasDoc := f.docComment(s)
			keyword := strings.Fields(f.slice(f.start(s), s.End()))
			kw := "const"
			for _, w := range keyword {
				if w == "const" || w == "let" || w == "var" || w == "using" {
					kw = w
					break
				}
			}
			for _, d := range decls {
				names := bindingNames(d.Name())
				if exported {
					for _, n := range names {
						exports[n] = false
					}
				}
				if !hasDoc || len(names) == 0 {
					continue
				}
				sym := Symbol{
					Name:      names[0],
					Kind:      "variable",
					Exported:  exported || local.exported[names[0]],
					Signature: f.variableSignature(kw, d),
					Line:      f.line(f.start(d)),
					DocLine:   f.line(docPos),
					EndLine:   f.line(s.End()),
					Doc:       jsdoc.Parse(raw),
				}
				if init := d.Initializer(); init != nil && (init.Kind == ts.KindArrowFunction || init.Kind == ts.KindFunctionExpression) {
					sym.Kind = "function"
				}
				setCall(&sym, names[0], local.importName(names[0], exported, false))
				m.Symbols = append(m.Symbols, sym)
			}
			continue
		}

		kind := declarationKind(s.Kind)
		if kind == "" {
			continue
		}
		name := "default"
		if n := s.Name(); n != nil {
			name = n.Text()
		}
		if exported && !isDefault {
			exports[name] = !local.values[name]
		}
		if raw, docPos, ok := f.docComment(s); ok {
			sym := Symbol{
				Name:      name,
				Kind:      kind,
				Exported:  exported || local.exported[name],
				Signature: f.signature(s),
				Line:      f.line(f.start(s)),
				DocLine:   f.line(docPos),
				EndLine:   f.line(s.End()),
				Doc:       jsdoc.Parse(raw),
			}
			if kind == "function" {
				setCall(&sym, name, local.importName(name, exported, isDefault))
			} else {
				sym.CallError = "a test block needs a function, but " + name + " is " + article(kind) + " " + kind
			}
			m.Symbols = append(m.Symbols, sym)
		}
		if owner := memberOwner(s); owner != nil {
			m.Symbols = append(m.Symbols, f.members(owner, name, exported || local.exported[name], local.importName(name, exported, isDefault))...)
		}
	}

	for name, typ := range exports {
		m.Exports = append(m.Exports, Export{Name: name, Type: typ})
	}
	sort.Slice(m.Exports, func(i, j int) bool { return m.Exports[i].Name < m.Exports[j].Name })
	return m, nil
}

// localExports is what the module's statements say about its own
// declarations, wherever they are: `export { f }` may come before or after f.
type localExports struct {
	// values are the declared names that exist at run time.
	values map[string]bool
	// exported are the names exported by a separate statement.
	exported map[string]bool
	// as is the name to import such an export by ("default" for the default
	// export), unless it is exported only as a type.
	as map[string]string
}

func collectLocalExports(stmts []*ts.Node) localExports {
	l := localExports{values: map[string]bool{}, exported: map[string]bool{}, as: map[string]string{}}
	export := func(name, as string, typeOnly bool) {
		l.exported[name] = true
		// Any name will do, but a named export needs no extra import.
		if prev, ok := l.as[name]; !typeOnly && (!ok || prev == "default") {
			l.as[name] = as
		}
	}
	for _, s := range stmts {
		switch s.Kind {
		case ts.KindVariableStatement:
			for _, d := range s.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes {
				for _, n := range bindingNames(d.Name()) {
					l.values[n] = true
				}
			}
		case ts.KindFunctionDeclaration, ts.KindClassDeclaration, ts.KindEnumDeclaration, ts.KindModuleDeclaration:
			if n := s.Name(); n != nil {
				l.values[n.Text()] = true
			}
		case ts.KindInterfaceDeclaration, ts.KindTypeAliasDeclaration:
			if n := s.Name(); !l.values[n.Text()] {
				l.values[n.Text()] = false
			}
		case ts.KindExportAssignment: // export default f
			if e := s.Expression(); e != nil && e.Kind == ts.KindIdentifier && !s.AsExportAssignment().IsExportEquals {
				export(e.Text(), "default", false)
			}
		case ts.KindExportDeclaration: // export { f, g as h }
			decl := s.AsExportDeclaration()
			if decl.ModuleSpecifier != nil || decl.ExportClause == nil || decl.ExportClause.Kind != ts.KindNamedExports {
				continue
			}
			for _, spec := range decl.ExportClause.Elements() {
				if spec.Name().Kind == ts.KindIdentifier {
					export(specifierLocalName(spec), spec.Name().Text(), decl.IsTypeOnly || spec.IsTypeOnly())
				}
			}
		}
	}
	return l
}

// specifierLocalName is f in both `export { f }` and `export { f as g }`.
func specifierLocalName(spec *ts.Node) string {
	if n := spec.PropertyName(); n != nil {
		return n.Text()
	}
	return spec.Name().Text()
}

// importName returns the name to import a declaration by: "default" for the
// default export, "" when it is not exported. exported and isDefault are the
// declaration's own modifiers.
func (l localExports) importName(name string, exported, isDefault bool) string {
	if exported && !isDefault {
		return name
	}
	if as := l.as[name]; as != "" {
		return as
	}
	if isDefault {
		return "default"
	}
	return ""
}

func setCall(sym *Symbol, name, importName string) {
	switch importName {
	case "default":
		sym.Call = DefaultImportName
		sym.CallDefault = true
	case "":
		sym.CallError = name + " is not exported, so a test block cannot import it"
	default:
		sym.Call = importName
	}
}

func declarationKind(k ts.Kind) string {
	switch k {
	case ts.KindFunctionDeclaration:
		return "function"
	case ts.KindClassDeclaration:
		return "class"
	case ts.KindInterfaceDeclaration:
		return "interface"
	case ts.KindTypeAliasDeclaration:
		return "type"
	case ts.KindEnumDeclaration:
		return "enum"
	case ts.KindModuleDeclaration:
		return "namespace"
	}
	return ""
}

// memberOwner returns the node whose members are documented on their own: a
// class, an interface or the object type of a type alias. nil for any other
// declaration.
func memberOwner(s *ts.Node) *ts.Node {
	switch s.Kind {
	case ts.KindClassDeclaration, ts.KindInterfaceDeclaration:
		return s
	case ts.KindTypeAliasDeclaration:
		if t := s.Type(); t != nil && t.Kind == ts.KindTypeLiteral {
			return t
		}
	}
	return nil
}

// memberKind returns "" for members that have no name to document them by,
// such as index signatures.
func memberKind(k ts.Kind) string {
	switch k {
	case ts.KindMethodDeclaration, ts.KindMethodSignature:
		return "method"
	case ts.KindPropertyDeclaration, ts.KindPropertySignature:
		return "property"
	case ts.KindConstructor:
		return "constructor"
	case ts.KindGetAccessor:
		return "getter"
	case ts.KindSetAccessor:
		return "setter"
	}
	return ""
}

func (f *file) members(owner *ts.Node, ownerName string, exported bool, importName string) []Symbol {
	var out []Symbol
	for _, mem := range owner.Members() {
		raw, docPos, ok := f.docComment(mem)
		if !ok {
			continue
		}
		flags := mem.ModifierFlags()
		static := flags&ts.ModifierFlagsStatic != 0
		kind := memberKind(mem.Kind)
		if kind == "" {
			continue
		}
		memName := "constructor"
		if n := mem.Name(); n != nil {
			if n.Kind == ts.KindComputedPropertyName {
				memName = f.slice(f.start(n), n.End()) // [Symbol.iterator]
			} else {
				memName = n.Text()
			}
		}
		sep := "#"
		if static {
			sep = "."
		}
		sym := Symbol{
			Name:      ownerName + sep + memName,
			Kind:      kind,
			Exported:  exported,
			Signature: f.signature(mem),
			Line:      f.line(f.start(mem)),
			DocLine:   f.line(docPos),
			EndLine:   f.line(mem.End()),
			Doc:       jsdoc.Parse(raw),
		}
		switch {
		case kind != "method":
			sym.CallError = "a test block needs a function, but " + sym.Name + " is " + article(kind) + " " + kind
		case !static:
			sym.CallError = "a test block cannot call the instance method " + sym.Name + "; use a ts block"
		case flags&ts.ModifierFlagsPrivate != 0 || mem.Name().Kind == ts.KindPrivateIdentifier:
			sym.CallError = sym.Name + " is private"
		default:
			setCall(&sym, ownerName, importName)
			if sym.Call != "" {
				sym.Call += "." + memName
			}
		}
		out = append(out, sym)
	}
	return out
}

// signature is the declaration's text without its body, or without the
// comments of its members when these are documented on their own.
func (f *file) signature(n *ts.Node) string {
	from := f.start(n)
	switch n.Kind {
	case ts.KindClassDeclaration:
		// The member list starts right after "{".
		to := n.MemberList().Loc.Pos() - 1
		return f.slice(from, to)
	case ts.KindInterfaceDeclaration, ts.KindTypeAliasDeclaration:
		owner := memberOwner(n)
		if owner == nil {
			break
		}
		var b strings.Builder
		for _, mem := range owner.Members() {
			if _, pos, ok := f.docComment(mem); ok && memberKind(mem.Kind) != "" {
				b.WriteString(f.text[from:pos])
				from = f.start(mem)
			}
		}
		b.WriteString(f.text[from:n.End()])
		return strings.TrimSuffix(strings.TrimSpace(b.String()), ";")
	case ts.KindFunctionDeclaration, ts.KindMethodDeclaration, ts.KindConstructor, ts.KindGetAccessor, ts.KindSetAccessor:
		if b := n.Body(); b != nil {
			return strings.TrimSuffix(f.slice(from, b.Pos()), ";")
		}
	}
	return strings.TrimSuffix(f.slice(from, n.End()), ";")
}

func (f *file) variableSignature(kw string, d *ts.Node) string {
	from := f.start(d)
	if t := d.Type(); t != nil {
		return kw + " " + f.slice(from, t.End())
	}
	init := d.Initializer()
	if init == nil {
		return kw + " " + f.slice(from, d.End())
	}
	if (init.Kind == ts.KindArrowFunction || init.Kind == ts.KindFunctionExpression) && init.Body() != nil {
		return kw + " " + f.slice(from, init.Body().Pos())
	}
	text := f.slice(from, d.End())
	if first, _, multi := strings.Cut(text, "\n"); multi {
		return kw + " " + first + " …"
	}
	return kw + " " + text
}

// collectExportDeclaration adds the names s exports to exports. values are
// the module's declarations, false when only types. It reports whether s has
// the default export.
func collectExportDeclaration(s *ts.Node, exports, values map[string]bool) (hasDefault bool) {
	decl := s.AsExportDeclaration()
	clause := decl.ExportClause
	if clause == nil {
		return false // export * from "...": not resolved
	}
	switch clause.Kind {
	case ts.KindNamespaceExport:
		exports[clause.Name().Text()] = decl.IsTypeOnly
	case ts.KindNamedExports:
		for _, spec := range clause.Elements() {
			name := spec.Name().Text()
			if name == "default" {
				hasDefault = true
				continue
			}
			typeOnly := decl.IsTypeOnly || spec.IsTypeOnly()
			if decl.ModuleSpecifier == nil {
				value, declared := values[specifierLocalName(spec)]
				typeOnly = typeOnly || declared && !value
			}
			exports[name] = typeOnly
		}
	}
	return hasDefault
}

// bindingNames returns the identifiers a binding name declares.
func bindingNames(n *ts.Node) []string {
	if n == nil {
		return nil
	}
	switch n.Kind {
	case ts.KindIdentifier:
		return []string{n.Text()}
	case ts.KindObjectBindingPattern, ts.KindArrayBindingPattern:
		var out []string
		for _, el := range n.Elements() {
			if el.Kind == ts.KindBindingElement {
				out = append(out, bindingNames(el.Name())...)
			}
		}
		return out
	}
	return nil
}

// DeclaredNames returns the names a code snippet declares or imports at its
// top level, so that generated imports do not collide with them.
func DeclaredNames(path, code string) (map[string]bool, error) {
	f, err := parse(path, code)
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, s := range f.sf.Statements.Nodes {
		switch s.Kind {
		case ts.KindImportDeclaration:
			clause := s.AsImportDeclaration().ImportClause
			if clause == nil {
				continue
			}
			if n := clause.Name(); n != nil {
				names[n.Text()] = true
			}
			nb := clause.AsImportClause().NamedBindings
			if nb == nil {
				continue
			}
			switch nb.Kind {
			case ts.KindNamespaceImport:
				names[nb.Name().Text()] = true
			case ts.KindNamedImports:
				for _, el := range nb.Elements() {
					names[el.Name().Text()] = true
				}
			}
		case ts.KindVariableStatement:
			for _, d := range s.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes {
				for _, n := range bindingNames(d.Name()) {
					names[n] = true
				}
			}
		case ts.KindImportEqualsDecl, ts.KindFunctionDeclaration, ts.KindClassDeclaration,
			ts.KindInterfaceDeclaration, ts.KindTypeAliasDeclaration, ts.KindEnumDeclaration, ts.KindModuleDeclaration:
			if n := s.Name(); n != nil && n.Kind == ts.KindIdentifier {
				names[n.Text()] = true
			}
		}
	}
	return names, nil
}

// ArgumentsEnd returns the index of the parenthesis closing the argument list
// that text starts with, or -1 when the arguments are not valid.
func ArgumentsEnd(text string) int {
	const path, callee = "/__testscript_arguments.ts", "f"
	f, err := parse(path, callee+text)
	if err != nil || len(f.sf.Statements.Nodes) == 0 {
		return -1
	}
	s := f.sf.Statements.Nodes[0]
	if s.Kind != ts.KindExpressionStatement {
		return -1
	}
	call := s.Expression()
	if call.Kind != ts.KindCallExpression || call.Expression().Kind != ts.KindIdentifier {
		return -1
	}
	// What follows is no valid code, and the parser may have recovered from
	// errors in the arguments, so check the call alone.
	if SyntaxError(path, f.text[:call.End()]) != "" {
		return -1
	}
	return call.End() - len(callee) - 1
}

// SyntaxError returns the first syntax error of code, or "".
func SyntaxError(path, code string) string {
	_, msg := FirstSyntaxError(path, code)
	return msg
}

// FirstSyntaxError returns the first syntax error of code and the 0-based
// line it is on. The message is "" when there is none.
func FirstSyntaxError(path, code string) (int, string) {
	f, err := parse(path, code)
	if err != nil {
		return 0, err.Error()
	}
	if ds := f.sf.Diagnostics(); len(ds) > 0 {
		return f.line(ds[0].Pos()) - 1, ds[0].String()
	}
	return 0, ""
}

func article(word string) string {
	if word != "" && strings.ContainsRune("aeiou", rune(word[0])) {
		return "an"
	}
	return "a"
}
