# testscript

JSDoc に書いたコードブロックをテストとして実行し、**ドキュメントとテスト結果を 1
枚の HTML (`test.html`) にまとめて出力する**ツールです。

[JSR](https://jsr.io/@askua/testscript) で公開しています。

- **使い方と仕様: [JSR のドキュメント](https://jsr.io/@askua/testscript/doc)**
  （`mod.ts` と `cli.ts` の JSDoc。書いてあることが仕様です）
- **レビューのための JSDoc の書き方（AI エージェント向けの指示の例も）:** JSR
  のドキュメントの「Writing for review」
- 構想: [docs/DRAFT.md](docs/DRAFT.md)
- 内部の設計: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)
- 設定の例（タスク、スクリプト、サーバー、CI）:
  [docs/CONFIGURATION.md](docs/CONFIGURATION.md)
- `test` ブロックの構文: [docs/TEST_BLOCK.md](docs/TEST_BLOCK.md)
  （テストを兼ねた仕様書）
- 仕様のモデルを総当たりで調べる例:
  [docs/MODEL_CHECKING.md](docs/MODEL_CHECKING.md)
- testscript 自身の設計のモデル: [docs/MODELS.md](docs/MODELS.md)
- 公開手順: [docs/PUBLISH.md](docs/PUBLISH.md)

```sh
# Deno
deno run -A jsr:@askua/testscript/cli src

# Node.js（22.18+ / 23.6+。型チェックに TypeScript 5.0+ が必要）
npx jsr add -D @askua/testscript
npm install -D typescript
node node_modules/@askua/testscript/cli.js src
```

## 書き方

````ts
/**
 * Adds two numbers.
 *
 * ```test
 * (1, 2): 3
 * (3, 4): 7
 * ```
 *
 * @example
 * ```ts
 * console.log(add(1, 2)); // 標準出力も test.html に載る
 * ```
 */
export function add(a: number, b: number): number {
  return a + b;
}
````

| 言語                        | 動作                                                                                                                                     | 成功条件                           |
| --------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------- |
| `ts` / `typescript` (`tsx`) | 型チェック付きで実行                                                                                                                     | 正常終了すること                   |
| `js` / `javascript` (`jsx`) | 実行                                                                                                                                     | 正常終了すること                   |
| `test`                      | 1 行 1 ケース `(引数): 期待値` で、ドキュメント対象の関数を呼ぶ。`関数名(引数): 期待値` なら export を名前で呼ぶ（`@module` でも使える） | 戻り値が期待値と構造的に等しいこと |

README などの Markdown ファイルも、`testscript src README.md`
のように渡せばテストできます（ディレクトリを渡したときも対象になります）。`test`
ブロックで呼ぶ関数は `ts pretest` ブロックで import
します。実行したくないブロックには `ts ignore` のように `ignore` を付けます。

`pretest`、`ignore`、比較の規則、ランタイムごとの違い、CLI のオプション、JSON
出力の形などは [JSR のドキュメント](https://jsr.io/@askua/testscript/doc)
を見てください。動く例は [example/math.ts](example/math.ts) と
[example/math.md](example/math.md)、失敗したときの表示は
[example/failing.ts](example/failing.ts)、サーバーを使う例は
[example/server](example/server) にあります。

## 開発

必要なもの: Go 1.27+, Deno 2.x, Node.js 22.18+, TypeScript 5.0+ の tsc
（`check:self` には Node.js と PATH の tsc が要ります。`deno test` の Node.js
向けテストは、なければスキップします）

```sh
deno task build   # lib/ を生成（下の test / check は自動で先に実行する）
deno task check   # 公開前のチェック一式（fmt / lint / go / deno / self / publish --dry-run）
deno task check:self   # testscript 自身の JSDoc と文書の例のレポート (test-self.html)
deno task test    # example/math.ts と math.md のレポート (test.html) を生成
deno task test:node   # 同じことを Node.js で
deno task test:failing   # わざと失敗する example/failing.ts のレポート (test-failing.html)
```

`deno test` の Node.js 向けテストは、`node`
がなければスキップします。型チェックには `TESTSCRIPT_TSC`（なければ PATH の
`tsc`）を使い、5.0
未満やない場合は型チェックなしで実行します（型エラーのテストはスキップ）。

```sh
TESTSCRIPT_TSC=path/to/node_modules/.bin/tsc deno task check
```

testscript 自身の JSDoc と文書（`docs/` と `README.md`）の例も testscript
で実行します（`check:self`）。ただし、
判定が壊れると自分のテストも通ってしまうので、比較・失敗の検出・タイムアウトは
`mod_test.ts` と Go のテストで確認します。

PR では `Report` ワークフローが `check:self` を（PR
の差分に印を付けて）実行し、`test-self.html` へのリンクと結果を PR
にコメントします（fork からの PR ではコメントせず、実行結果の Summary
にだけリンクを載せます）。

`lib/` はすべて生成物で、コミットしていません。clone した直後に `cli.ts` や
`deno test` を直接実行するときは、先に `deno task build` が必要です。

- `testscript_wasm.ts`: Wasm の埋め込み
- `wasm_exec.js`: ビルドに使った Go の配布物からのコピー
- `THIRD_PARTY_NOTICES.txt`: Wasm に含まれるソフトウェアのライセンス
- `version.ts`: `deno.json` の `version`（`deno.json` は公開しないため）

## License

[MIT](LICENSE)

同梱の Wasm に含まれるソフトウェア（Go、typescript-go、goldmark など）の
ライセンスは、配布パッケージの `lib/THIRD_PARTY_NOTICES.txt` にあります。
