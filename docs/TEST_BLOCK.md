# test ブロックの構文

`test` ブロックの 1 行をどう読み取るかの仕様。下の表はすべて testscript で実行して
確かめている（`deno task check:self`）。使い方は
[JSR のドキュメント](https://jsr.io/@askua/testscript/doc)を参照。

表の `parse(行)` は、その行を Core に渡した結果を返す。

- 正しい行: `[名前, 引数, 期待値]`
- 正しくない行: `{ error: メッセージ }`

## 引数と期待値

`(引数): 期待値` で、ドキュメント対象の関数を呼ぶ。名前は空になる。

```test
parse('(1, 2): 3'): ["", "1, 2", "3"]
parse('(): undefined'): ["", "", "undefined"]
parse('(-1): throws'): ["", "-1", "throws"]
parse('(add(1, 2)): 3'): ["", "add(1, 2)", "3"]
```

## 名前で呼ぶ

`名前(引数): 期待値` で、export を名前で呼ぶ。名前は識別子か、それをドットで
つないだもの。ドットの後には `delete` のような予約語も書ける。

```test
parse('add(1, 2): 3'): ["add", "1, 2", "3"]
parse('Point.origin(): { x: 0 }'): ["Point.origin", "", "{ x: 0 }"]
parse('a.b.delete(")"): throws'): ["a.b.delete", '")"', "throws"]
parse('$_1(f(1)): g(2)'): ["$_1", "f(1)", "g(2)"]
parse('足す(1): 2'): ["足す", "1", "2"]
```

## 引数の終わり

引数は、対応する `)` まで。文字列、正規表現、コメント、テンプレートリテラルの中の
かっこは数えない。

```test
parse('f("a)", [1, (2)]): { x: "):" }'): ["f", '"a)", [1, (2)]', '{ x: "):" }']
parse('f(/[)]/): true'): ["f", "/[)]/", "true"]
parse('f(/\\(/g, 4 / 2): "/"'): ["f", "/\\(/g, 4 / 2", '"/"']
parse('f(1 /* ): */): 1'): ["f", "1 /* ): */", "1"]
parse('f(`${g("`")})`): 1'): ["f", '`${g("`")})`', "1"]
```

## コロンを含む式

引数の中のコロンは、期待値との区切りにならない。

```test
parse('f((a: number): number => a): 1'): ["f", "(a: number): number => a", "1"]
parse('f(x ? (a) : b): (c)'): ["f", "x ? (a) : b", "(c)"]
```

## 空白

行の前後、コロンの前後、引数の前後の空白は無視する。名前と `(` の間には置けない。

```test
parse('  f( 1 )  :  1  '): ["f", "1", "1"]
parse('  (1): 1'): ["", "1", "1"]
parse('f (1): 1'): { error: FORM }
```

空行は読み飛ばす。ケースが 1 つもないブロックはエラーになる。

```test
parse('\nf(1): 1\n'): ["f", "1", "1"]
parse(''): { error: "the test block has no cases" }
```

## 名前に書けない式

呼び出す式は書けない。`ts` ブロックに書く。

```test
parse('new Point(1): 1'): { error: FORM }
parse('await f(1): 1'): { error: FORM }
parse('a["b"](1): 1'): { error: FORM }
parse('a?.b(1): 1'): { error: FORM }
parse('f<number>(1): 1'): { error: FORM }
parse('.a(1): 1'): { error: FORM }
parse('a.(1): 1'): { error: FORM }
parse('a..b(1): 1'): { error: FORM }
parse('1a(1): 1'): { error: FORM }
parse('#a(1): 1'): { error: FORM }
```

## 呼び出しは 1 回だけ

```test
parse('f(1)(2): 3'): { error: "expected `:` after the arguments" }
parse('f(1).g(2): 3'): { error: "expected `:` after the arguments" }
parse('f(1), g(2): 3'): { error: "expected `:` after the arguments" }
parse('f(1); g(2): 3'): { error: "expected `:` after the arguments" }
```

## 足りないもの

```test
parse('f: 1'): { error: FORM }
parse('1, 2: 3'): { error: FORM }
parse('f(1) 3'): { error: "expected `:` after the arguments" }
parse('f(1):'): { error: "missing the expected value after `:`" }
parse('f((1): 2'): { error: "unbalanced parentheses" }
parse('f(/[)/): 1'): { error: "unbalanced parentheses" }
```

## コメントは書けない

ケースの意味は、JSDoc では `@example` のタイトルに、Markdown では見出しに書く。

```test
parse('// why'): { error: "a test block has no comments: write `@example <comment>` (in Markdown, a heading) above a test block of its own" }
```

期待値の後のコメントは、期待値の一部として読む。

```test
parse('f(1): 2 // two'): ["f", "1", "2 // two"]
```

## 表の作り方

`parse` は Wasm にした Core を呼ぶ。`()` で始まる行には対象の関数が要るので、
それだけ JSDoc に入れて渡す。`FORM` は、行の形が違うときのメッセージ。

```ts pretest
import { loadCore } from "../src/wasm.ts";

const FORM =
  "expected `(arguments): expected` or `name(arguments): expected`";

interface TestBlock {
  error?: string;
  cases?: { name?: string; args: string; expected: string }[];
  caseErrors?: { message: string }[];
}

const core = await loadCore();

function parse(line: string) {
  const fence = "```";
  const block = `${fence}test\n${line}\n${fence}\n`;
  const [input, find] = line.trimStart().startsWith("(")
    ? [
      {
        path: "/w/m.ts",
        text: `/**\n${block}*/\nexport function target() {}\n`,
      },
      // deno-lint-ignore no-explicit-any
      (file: any) => file.symbols[0].doc.description[0],
    ]
    : [
      {
        path: "/w/m.md",
        text: `${fence}ts pretest\nlet add, Point, a, $_1, 足す, f;\n${fence}\n${block}`,
      },
      // deno-lint-ignore no-explicit-any
      (file: any) => file.doc.description[1],
    ];
  const found: TestBlock = find(core.plan([input]).plan.files[0]);
  const error = found.error ?? found.caseErrors?.[0].message;
  if (error !== undefined) return { error };
  const { name = "", args, expected } = found.cases![0];
  return [name, args, expected];
}
```
