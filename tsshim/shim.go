// Package tsshim re-exports the parts of typescript-go (TypeScript 7, the Go
// port of tsc) that testscript needs.
//
// typescript-go keeps everything under internal/, which Go only lets code
// inside github.com/microsoft/typescript-go/... import. This tiny module is
// declared under that import path (and wired in with a replace directive) for
// exactly that reason. It holds no logic of its own: only aliases.
package tsshim

import (
	"github.com/microsoft/typescript-go/internal/ast"
	"github.com/microsoft/typescript-go/internal/core"
	"github.com/microsoft/typescript-go/internal/parser"
	"github.com/microsoft/typescript-go/internal/scanner"
	"github.com/microsoft/typescript-go/internal/tspath"
)

type (
	Node                           = ast.Node
	SourceFile                     = ast.SourceFile
	Kind                           = ast.Kind
	ModifierFlags                  = ast.ModifierFlags
	SourceFileParseOptions         = ast.SourceFileParseOptions
	ExternalModuleIndicatorOptions = ast.ExternalModuleIndicatorOptions
	CommentRange                   = ast.CommentRange
	ScriptKind                     = core.ScriptKind
	Path                           = tspath.Path
)

var (
	ParseSourceFile           = parser.ParseSourceFile
	GetScriptKindFromFileName = core.GetScriptKindFromFileName
	GetLeadingCommentRanges   = scanner.GetLeadingCommentRanges
	SkipTrivia                = scanner.SkipTrivia
	IsIdentifier              = ast.IsIdentifier
)

const (
	ModifierFlagsExport  = ast.ModifierFlagsExport
	ModifierFlagsDefault = ast.ModifierFlagsDefault
	ModifierFlagsStatic  = ast.ModifierFlagsStatic
	ModifierFlagsPrivate = ast.ModifierFlagsPrivate
	ModifierFlagsAmbient = ast.ModifierFlagsAmbient

	ScriptKindTS  = core.ScriptKindTS
	ScriptKindTSX = core.ScriptKindTSX
	ScriptKindJS  = core.ScriptKindJS
	ScriptKindJSX = core.ScriptKindJSX

	KindMultiLineCommentTrivia = ast.KindMultiLineCommentTrivia

	KindFunctionDeclaration      = ast.KindFunctionDeclaration
	KindClassDeclaration         = ast.KindClassDeclaration
	KindInterfaceDeclaration     = ast.KindInterfaceDeclaration
	KindTypeAliasDeclaration     = ast.KindTypeAliasDeclaration
	KindEnumDeclaration          = ast.KindEnumDeclaration
	KindModuleDeclaration        = ast.KindModuleDeclaration
	KindVariableStatement        = ast.KindVariableStatement
	KindImportDeclaration        = ast.KindImportDeclaration
	KindImportEqualsDecl         = ast.KindImportEqualsDeclaration
	KindExportDeclaration        = ast.KindExportDeclaration
	KindExportAssignment         = ast.KindExportAssignment
	KindExpressionStatement      = ast.KindExpressionStatement
	KindCallExpression           = ast.KindCallExpression
	KindArrayLiteralExpression   = ast.KindArrayLiteralExpression
	KindObjectLiteralExpression  = ast.KindObjectLiteralExpression
	KindNewExpression            = ast.KindNewExpression
	KindPropertyAssignment       = ast.KindPropertyAssignment
	KindPropertyAccessExpression = ast.KindPropertyAccessExpression
	KindParenthesizedExpression  = ast.KindParenthesizedExpression
	KindAwaitExpression          = ast.KindAwaitExpression
	KindSpreadElement            = ast.KindSpreadElement
	KindSpreadAssignment         = ast.KindSpreadAssignment
	KindAsExpression             = ast.KindAsExpression
	KindSatisfiesExpression      = ast.KindSatisfiesExpression
	KindNamespaceImport          = ast.KindNamespaceImport
	KindNamedImports             = ast.KindNamedImports
	KindNamedExports             = ast.KindNamedExports
	KindNamespaceExport          = ast.KindNamespaceExport
	KindMethodDeclaration        = ast.KindMethodDeclaration
	KindPropertyDeclaration      = ast.KindPropertyDeclaration
	KindConstructor              = ast.KindConstructor
	KindGetAccessor              = ast.KindGetAccessor
	KindSetAccessor              = ast.KindSetAccessor
	KindArrowFunction            = ast.KindArrowFunction
	KindFunctionExpression       = ast.KindFunctionExpression
	KindIdentifier               = ast.KindIdentifier
	KindPrivateIdentifier        = ast.KindPrivateIdentifier
	KindObjectBindingPattern     = ast.KindObjectBindingPattern
	KindArrayBindingPattern      = ast.KindArrayBindingPattern
	KindBindingElement           = ast.KindBindingElement
	KindOmittedExpression        = ast.KindOmittedExpression
)
