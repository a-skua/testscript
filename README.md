# testscript

JSDoc に書いたコードブロックをテストとして実行し、**ドキュメントとテスト結果を 1
枚の HTML (`test.html`) にまとめて出力する**ツールです。

- 構想: [docs/DRAFT.md](docs/DRAFT.md)
- 確定している仕様: [docs/SPEC.md](docs/SPEC.md)
- 公開手順: [docs/PUBLISH.md](docs/PUBLISH.md)

[JSR](https://jsr.io/@askua/testscript) で公開しています。

```sh
# Deno
deno run -A jsr:@askua/testscript/cli src

# Node.js（条件は「Node.js で使う」を参照）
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

実行されるコードブロックは 3 種類です。

| 言語                        | 動作                                                            | 成功条件                           |
| --------------------------- | --------------------------------------------------------------- | ---------------------------------- |
| `ts` / `typescript` (`tsx`) | 型チェック付きで実行 (`deno run --check` / `tsc` → `node`)      | 正常終了すること                   |
| `js` / `javascript` (`jsx`) | 実行                                                            | 正常終了すること                   |
| `test`                      | 1 行 1 ケース `(引数): 期待値` で、ドキュメント対象の関数を呼ぶ | 戻り値が期待値と構造的に等しいこと |

- `ts`/`js` ブロックには、対象モジュールの export がすべて自動で import
  されます（`deno test --doc` と同じ挙動）。スニペット自身が同名を
  import/宣言している場合はそちらが優先されます。
- `test` ブロックの詳細
  - 引数と期待値は任意の JS/TS 式です: `([1, 2]): { sum: 3 }`,
    `(): new Vec(0, 0)`
  - 戻り値が Promise なら await してから比較します
  - 期待値に `throws` と書くと「例外を投げる（reject する）こと」を期待します
  - `//` で始まる行はコメント
  - ケースは 1 行で書きます。長い引数と期待値は、`test.html`
    の表では配列・オブジェクト・引数の区切りで改行して表示します
  - 比較は deep
    equal（プロトタイプ・Map・Set・Date・RegExp・URL・ArrayBuffer・NaN
    対応）。`#x` のようなプライベートフィールドは外から読めないので比較しません
  - 対象にできるのは export された関数・関数を代入した変数・static
    メソッド。インスタンスメソッドは `ts` ブロックで書いてください
  - 1
    行の構文エラーや型エラーがあっても、他のケースの結果は表に出ます（ブロック自体は失敗扱い）
- `test` ブロックにほかのモジュールの値や準備が必要なら、`ts` / `js` ブロックに
  `pretest` を付けて書きます（下の「`test` ブロックの準備」を参照）。
- `` ```ts ignore `` のように `ignore` を付けると実行しません。`sh`
  など他の言語は表示のみ。
- スタックトレースや型エラーの位置は、生成コードではなくドキュメントの行番号に書き換えて表示します。

### `test` ブロックの準備（`pretest`）

`` ```ts pretest `` のコードは、`test`
ブロックのケースの前に実行されます。import
や宣言した名前を、引数と期待値で使えます。

````ts
/**
 * ```ts pretest
 * import { ok } from "@askua/core/result";
 * ```
 *
 * ```test
 * ([]): ok({ debit: [], credit: [] })
 * ```
 */
````

- 同じ JSDoc のすべての `test` ブロックに効きます。`@module` の JSDoc
  に書くと、そのファイルのすべての `test` ブロックに効きます（`@module`
  のものが先）。`ts` / `js` ブロックには効きません。
- `test` ブロックごとに 1 回実行します。ケースごとではありません。
- 対象モジュールの export と同じ名前を宣言すると、ケースの中では `pretest`
  の名前が優先されます。テスト対象の関数の呼び出しは変わりません。
- 複数の `pretest` で同じ名前を宣言するとエラーです。
- エラーがあると、それを使う `test` ブロックが失敗します。使う `test`
  ブロックがない `pretest` もエラーです。
- `js` と書いても TypeScript として型チェックします。`tsx` / `jsx`
  は使えません。
- レポートにはコードだけを表示し、件数と JSON には含めません（`pretest`
  自体のエラーを除く）。

## CLI

```
testscript [options] [paths...] [-- flags for each "deno run" / "node"]

  -o, --output <file>   出力先 (default: test.html / test.json)
  -f, --format <name>   html (ドキュメント + 結果) | json (結果だけ)
                        (default: 出力先が .json なら json、それ以外は html)
  -r, --runtime <name>  例を実行するランタイム: deno | node
                        (default: testscript 自身を動かしているランタイム)
      --no-check        TypeScript の例を型チェックしない
      --tsc <path>      node で型チェックに使う tsc
                        (default: 最寄りの node_modules/.bin/tsc → PATH の tsc)
  -j, --jobs <n>        並列数
      --timeout <ms>    1 例あたりの制限時間 (default: 60000)
      --title <text>    レポートのタイトル
  -q, --quiet           失敗とサマリだけ表示
```

- パスはファイルでもディレクトリでも、いくつでも渡せます。すべてのファイルが 1
  つのレポートにまとまります: `testscript src lib/util.ts`
- パス省略時はカレントディレクトリ以下の `.ts/.tsx/.mts/.js/.jsx/.mjs`
  を対象にします（`node_modules`、`.`
  で始まるもの、`*.d.ts`、`*_test.*`/`*.test.*` は除外）。
- deno では、例は権限なし (`--no-prompt`) で実行されます。必要なら `--` の後ろに
  `deno run` のフラグを渡します: `testscript src -- --allow-read`
- 失敗があれば exit code 1。

ライブラリとしても使えます:
`import { testscript } from "@askua/testscript"`（`mod.ts` の JSDoc 参照）。

### JSON 出力

`-o test.json`（または `-f json`）で、ドキュメントを含まない結果だけの JSON
を出力します。CI や他のツール、AI に結果を渡す用途向けです。HTML
と同じ集計から作るので、判定と件数は HTML と一致します。

```jsonc
{
  "version": 1, // 形が非互換に変わるときだけ上がる
  "meta": {
    "title": "…",
    "root": "/abs/path",
    "generatedAt": "…",
    "runtime": "Deno 2.8.2 · TypeScript 6.0.3"
  },
  "status": "fail", // pass | fail | ""（実行対象なし）
  "summary": {
    "passed": 10,
    "failed": 7,
    "ignored": 1,
    "casesPassed": 22,
    "casesFailed": 5
  },
  "files": [{
    "path": "example/failing.ts", // root からの相対パス
    "status": "fail",
    "blocks": [{ // 実行対象のコードブロックだけ（ts/js/test。ignore 付きは status: "ignored"）
      "symbol": "double", // モジュールの JSDoc なら "(module)"
      "line": 17, // ブロックの最初の行（1 始まり）
      "lang": "test",
      "info": "test",
      "code": "(1): 2\n(3): 6\n(4): 8",
      "status": "fail",
      "durationMs": 230.5,
      "stdout": "…",
      "stderr": "…",
      "error": "…", // あるときだけ
      "cases": [
        {
          "line": 18,
          "call": "double(3)",
          "expected": "6",
          "actual": "7",
          "status": "fail"
        }
      ],
      "caseErrors": [
        {
          "line": 36,
          "source": "(\"7\" 42",
          "message": "unbalanced parentheses"
        }
      ]
    }]
  }],
  "failures": [
    {
      "file": "example/failing.ts",
      "line": 17,
      "symbol": "double",
      "message": "double(3): expected 6, got 7"
    }
  ]
}
```

## Node.js で使う

ホスト（`cli.ts` / `mod.ts`）は `node:`
の組み込みモジュールだけで書いてあるので、Deno でも Node.js
でも動きます。例を実行するランタイムは `--runtime` で選べます（省略時は
testscript 自身を動かしているランタイム）。

```sh
node cli.ts src                          # Node.js で例を実行
deno run -A cli.ts --runtime node src    # Deno から起動して、例は Node.js で
node cli.ts --runtime deno src           # Node.js から起動して、例は Deno で
```

JSR は npm の `bin` を配れない（npm 互換レイヤーに `bin` がない）ので、Node.js
では `node_modules` にインストールされた JS を直接実行します。

```sh
npx jsr add -D @askua/testscript
npm install -D typescript   # 型チェック用
node node_modules/@askua/testscript/cli.js src
```

ドキュメント対象のファイルは ES Module である必要があります。`package.json` が
`"type": "commonjs"`（`npm init` が書くことがあります）だと export
を読み込めずに失敗するので、`"type": "module"` にしてください。

`package.json` の `scripts` に書いておくと便利です:
`"testscript": "node node_modules/@askua/testscript/cli.js src"`

`--runtime node` のときの動き:

- **実行**: `node` でそのまま実行します。TypeScript は Node.js の type stripping
  で動くので、**Node.js 22.18+ / 23.6+** が必要です（開発時は 24.0.1
  で確認）。生成するプログラムは `.mts` / `.mjs` なので、`package.json` の
  `"type"` にかかわらず ES Module として動きます。
- **型チェック**: 実行の前に `tsc` で型チェックします（**TypeScript 5.0
  以上**）。tsc は最寄りの `node_modules/.bin/tsc`、なければ PATH の `tsc`
  を使います（`--tsc` で指定可能）。tsc
  がない、または古い場合はエラーで止まります。型チェックしないなら `--no-check`
  を付けてください。
  - ディレクトリごとに一時的な tsconfig.json を作り、プロジェクトの最寄りの
    `tsconfig.json` を `extends` します。なので `types` / `lib` / `strict`
    などはプロジェクトの設定に従います。tsconfig.json がない場合は `strict` +
    `esnext` + `moduleResolution: bundler` を使い、`@types/node` があれば
    `types: ["node"]` を付けます。
  - deno と同様、型エラーのある `ts` ブロックは実行しません。`test`
    ブロックは型エラーがあっても各ケースを実行して結果を表に出します（ブロックは失敗扱い）。
- **サンドボックスなし**: deno
  と違い、例は権限の制限なしで実行されます。制限したい場合は
  `-- --permission --allow-fs-read=...` のように Node.js の permission model
  のフラグを渡せます（この組み合わせは未検証）。
- type stripping で消せない構文（`enum`、`namespace`、constructor の parameter
  properties など）は、ドキュメント対象のファイルも含めて Node.js
  では動きません。`-- --experimental-transform-types`
  を渡すか、消せる構文で書いてください。
- `tsx` / `jsx` ブロックは Node.js では実行できません。
- ファイル名に `#` `?` `%` を含むファイルは tsc が import を解決できないので、
  `--no-check` が必要です。
- `node cli.ts` 自体の起動時に Node.js の type stripping の ExperimentalWarning
  が出ます。気になる場合は `node --disable-warning=ExperimentalWarning cli.ts`
  で起動してください（`deno task test:node` はこの形です）。

## 構成

```
Deno / Node.js (host: I/O と実行)           Go → Wasm (core: 解析と生成)
─────────────────────────                  ───────────────────────────────
cli.ts / mod.ts                             cmd/testscript-wasm  syscall/js で plan/render を公開
  ファイル収集・読み込み  ──plan(JSON)──▶    internal/extract    typescript-go (TS7) のパーサで AST 解析
                                             internal/jsdoc      JSDoc → 説明/タグ/コードブロック
  各ジョブを                ◀──jobs──        internal/testblock  `(args): expected` のパース
  deno run --check か                        internal/plan       実行用プログラム生成・行番号マップ
  tsc → node で実行 (src/run.ts)
  stdout/stderr 収集      ──render(JSON)──▶  internal/report     HTML 生成 (goldmark で Markdown)
  test.html 書き出し      ◀──HTML──
```

- **TS7 (typescript-go) の利用**: typescript-go は全パッケージが `internal/`
  配下で、通常は外部から import できません。 `tsshim/` に
  `github.com/microsoft/typescript-go/shim/testscript`
  というモジュールパスの小さなモジュールを置き、 `replace` で参照することで Go
  の internal 制約を満たしています（型エイリアスと関数変数のみ）。
- **Wasm**: `GOOS=js GOARCH=wasm` でビルドし、gzip して base64 にした文字列を
  `lib/testscript_wasm.ts`（約 5.3MB、`scripts/build.ts` が生成）として同梱。
  `import` で読み込むので、ローカルでも JSR(https) 経由でも、JSR の npm
  互換レイヤーやバンドラ経由でも、ファイルの置き場所に関係なく一緒に配られます。
  ホストは `DecompressionStream` で展開します。
  - `-buildvcs=false` でビルドします。付けないと Go がコミットハッシュと dirty
    フラグを埋め込むので、コミットするたびに Wasm が変わってしまいます。
  - `html/template` は使っていません。reflect の `MethodByName`
    が使われるとリンカのデッドコード除去が効かなくなり、 TypeScript AST
    の全メソッドが残って 15MB → 60MB に膨らむためです。
- Wasm からはプロセスを起動できないので、スニペットの実行はホスト (Deno /
  Node.js) が担当します。
  実行用ファイルはドキュメント対象ファイルと同じディレクトリに
  `.testscript-<pid>-<乱数>-<job>.ts`
  として一時的に書き、終了後に削除します（相対 import
  をそのまま解決させるため）。`test`
  ブロックの比較などを行う共通のモジュールも、同じディレクトリに書きます。
- **型チェックはまとめて 1 回**: 全ジョブのプログラムを書き出してから、deno では
  `deno check` を 1 回、node ではディレクトリごとに `tsc` を 1
  回実行し、各ジョブは型チェックなしで実行します。エラーは生成ファイルごとに
  振り分けます。振り分けられない出力（ドキュメント対象のファイル自体の型エラー、
  `deno check` が受け付けない `--` 以降のフラグなど）があったときは、従来どおり
  各ジョブの実行時に型チェックします。

## 開発

必要なもの: Go 1.27+, Deno 2.x（Node.js 側のテストには Node.js 22.18+ と
TypeScript 5.0+ の tsc）

```sh
deno task build   # lib/ を生成（下の test / check は自動で先に実行する）
deno task check   # 公開前のチェック一式（fmt / lint / go / deno / self / publish --dry-run）
deno task check:self   # testscript 自身の JSDoc の例のレポート (test-self.html)
deno task test    # example/math.ts のレポート (test.html) を生成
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

testscript 自身の JSDoc の例も testscript で実行します（`check:self`）。ただし、
判定が壊れると自分のテストも通ってしまうので、比較・失敗の検出・タイムアウトは
`mod_test.ts` と Go のテストで確認します。

PR では `Report` ワークフローが `check:self` を実行し、`test-self.html`
へのリンクと結果を PR にコメントします（fork からの PR
ではコメントせず、実行結果の Summary にだけリンクを載せます）。

`lib/` はすべて生成物で、コミットしていません。clone した直後に `cli.ts` や
`deno test` を直接実行するときは、先に `deno task build` が必要です。

- `testscript_wasm.ts`: Wasm の埋め込み
- `wasm_exec.js`: ビルドに使った Go の配布物からのコピー
- `THIRD_PARTY_NOTICES.txt`: Wasm に含まれるソフトウェアのライセンス

## 現状の制約

- 型チェックは Deno 同梱の TypeScript か、Node.js では利用者の tsc
  で行います（同梱の TS7 は解析のみに使用）。
- `export * from "..."` で再エクスポートされた名前は自動 import されません。
- `test` ブロックはインスタンスメソッド・非 export
  関数に使えません（エラーとして報告）。
- 1 コードブロック = 1 `deno run` / `node`
  プロセスなので、例が多いと起動コストがかかります（型チェックはまとめて行います）。
- 型チェックをまとめて行うので、`declare global`
  のようなグローバルな宣言はほかの例にも見えます。
- Windows のパスは未検証です。
- Go モジュールとしての利用（`go install` など）は想定していません（`tsshim` を
  `replace` で参照しているため）。配布は JSR のみです。

## License

[MIT](LICENSE)

同梱の Wasm に含まれるソフトウェア（Go、typescript-go、goldmark など）の
ライセンスは、配布パッケージの `lib/THIRD_PARTY_NOTICES.txt` にあります。
