// Package tsshim re-exports the parts of TypeScript 7 (the Go port of tsc,
// in the tsc/ module of microsoft/TypeScript) that testscript needs.
//
// TypeScript keeps everything under internal/, which Go only lets code
// inside github.com/microsoft/TypeScript/tsc/... import. This tiny module is
// declared under that import path (and wired in with a replace directive) for
// exactly that reason. It holds no logic of its own: only aliases.
package tsshim

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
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
	RootedFilePath                 = tspath.RootedFilePath
)

var (
	ParseSourceFile           = parser.ParseSourceFile
	GetScriptKindFromFileName = core.GetScriptKindFromFileName
	GetLeadingCommentRanges   = scanner.GetLeadingCommentRanges
	SkipTrivia                = scanner.SkipTrivia
	IsIdentifier              = ast.IsIdentifier
	NewScanner                = scanner.NewScanner

	IsStatementButNotDeclaration        = ast.IsStatementButNotDeclaration
	IsExclusivelyTypeOnlyImportOrExport = ast.IsExclusivelyTypeOnlyImportOrExport
	HasAmbientModifier                  = ast.HasAmbientModifier
	SkipOuterExpressions                = ast.SkipOuterExpressions
)

const (
	ModifierFlagsExport   = ast.ModifierFlagsExport
	ModifierFlagsDefault  = ast.ModifierFlagsDefault
	ModifierFlagsStatic   = ast.ModifierFlagsStatic
	ModifierFlagsPrivate  = ast.ModifierFlagsPrivate
	ModifierFlagsAmbient  = ast.ModifierFlagsAmbient
	ModifierFlagsAbstract = ast.ModifierFlagsAbstract

	OEKAll = ast.OEKAll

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
	KindMethodSignature          = ast.KindMethodSignature
	KindPropertySignature        = ast.KindPropertySignature
	KindTypeLiteral              = ast.KindTypeLiteral
	KindComputedPropertyName     = ast.KindComputedPropertyName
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
	KindBlock                    = ast.KindBlock
	KindEmptyStatement           = ast.KindEmptyStatement
	KindNotEmittedStatement      = ast.KindNotEmittedStatement
	KindClassStaticBlock         = ast.KindClassStaticBlockDeclaration

	// Tokens.
	TokenFlagsUnterminated            = ast.TokenFlagsUnterminated
	KindUnknown                       = ast.KindUnknown
	KindEndOfFile                     = ast.KindEndOfFile
	KindSlashToken                    = ast.KindSlashToken
	KindSlashEqualsToken              = ast.KindSlashEqualsToken
	KindOpenBraceToken                = ast.KindOpenBraceToken
	KindCloseBraceToken               = ast.KindCloseBraceToken
	KindCloseParenToken               = ast.KindCloseParenToken
	KindCloseBracketToken             = ast.KindCloseBracketToken
	KindDotToken                      = ast.KindDotToken
	KindQuestionDotToken              = ast.KindQuestionDotToken
	KindColonToken                    = ast.KindColonToken
	KindBarToken                      = ast.KindBarToken
	KindAmpersandToken                = ast.KindAmpersandToken
	KindLessThanToken                 = ast.KindLessThanToken
	KindEqualsGreaterThanToken        = ast.KindEqualsGreaterThanToken
	KindCommaToken                    = ast.KindCommaToken
	KindNumericLiteral                = ast.KindNumericLiteral
	KindBigIntLiteral                 = ast.KindBigIntLiteral
	KindStringLiteral                 = ast.KindStringLiteral
	KindRegularExpressionLiteral      = ast.KindRegularExpressionLiteral
	KindNoSubstitutionTemplateLiteral = ast.KindNoSubstitutionTemplateLiteral
	KindTemplateHead                  = ast.KindTemplateHead
	KindTemplateTail                  = ast.KindTemplateTail
	KindThisKeyword                   = ast.KindThisKeyword
	KindSuperKeyword                  = ast.KindSuperKeyword
	KindNullKeyword                   = ast.KindNullKeyword
	KindTrueKeyword                   = ast.KindTrueKeyword
	KindFalseKeyword                  = ast.KindFalseKeyword
	KindUndefinedKeyword              = ast.KindUndefinedKeyword
	KindAnyKeyword                    = ast.KindAnyKeyword
	KindBooleanKeyword                = ast.KindBooleanKeyword
	KindNeverKeyword                  = ast.KindNeverKeyword
	KindNumberKeyword                 = ast.KindNumberKeyword
	KindObjectKeyword                 = ast.KindObjectKeyword
	KindStringKeyword                 = ast.KindStringKeyword
	KindSymbolKeyword                 = ast.KindSymbolKeyword
	KindUnknownKeyword                = ast.KindUnknownKeyword
	KindBigIntKeyword                 = ast.KindBigIntKeyword
	KindAsKeyword                     = ast.KindAsKeyword
	KindAsyncKeyword                  = ast.KindAsyncKeyword
	KindAwaitKeyword                  = ast.KindAwaitKeyword
	KindOfKeyword                     = ast.KindOfKeyword
	KindReadonlyKeyword               = ast.KindReadonlyKeyword
	KindIsKeyword                     = ast.KindIsKeyword
	KindSatisfiesKeyword              = ast.KindSatisfiesKeyword
	KindFirstKeyword                  = ast.KindFirstKeyword
	KindLastKeyword                   = ast.KindLastKeyword
	KindLastReservedWord              = ast.KindLastReservedWord
	KindFirstLiteralToken             = ast.KindFirstLiteralToken
	KindLastLiteralToken              = ast.KindLastLiteralToken
	KindPlusPlusToken                 = ast.KindPlusPlusToken
	KindMinusMinusToken               = ast.KindMinusMinusToken
	KindJsxText                       = ast.KindJsxText
)
