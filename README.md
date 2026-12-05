# testscript

JSDoc に書いたコードブロックをテストとして実行し、**ドキュメントとテスト結果を 1
枚の HTML (`test.html`) にまとめて出力する**ツールです。

- 構想: [docs/DRAFT.md](docs/DRAFT.md)
- 現状と動作確認の手順: [docs/STATUS.md](docs/STATUS.md)

```sh
deno task test          # example/ を対象に実行し test.html を生成
deno run -A cli.ts src  # 任意のディレクトリ/ファイルを対象に実行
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
| `ts` / `typescript` (`tsx`) | 型チェック付きで実行 (`deno run --check`)                       | 正常終了すること                   |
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
  - 比較は deep equal（プロトタイプ・Map・Set・Date・RegExp・NaN 対応）
  - 対象にできるのは export された関数・関数を代入した変数・static
    メソッド。インスタンスメソッドは `ts` ブロックで書いてください
  - 1
    行の構文エラーや型エラーがあっても、他のケースの結果は表に出ます（ブロック自体は失敗扱い）
- `` ```ts ignore `` のように `ignore` を付けると実行しません。`sh`
  など他の言語は表示のみ。
- スタックトレースや型エラーの位置は、生成コードではなくドキュメントの行番号に書き換えて表示します。

## CLI

```
testscript [options] [paths...] [-- flags for each "deno run"]

  -o, --output <file>   出力先 (default: test.html)
  -j, --jobs <n>        並列数
      --timeout <ms>    1 例あたりの制限時間 (default: 60000)
      --title <text>    レポートのタイトル
  -q, --quiet           失敗とサマリだけ表示
```

- パス省略時はカレントディレクトリ以下の `.ts/.tsx/.mts/.js/.jsx/.mjs`
  を対象にします（`node_modules`、`.`
  で始まるもの、`*.d.ts`、`*_test.*`/`*.test.*` は除外）。
- 例は権限なし (`--no-prompt`) で実行されます。必要なら `--` の後ろに `deno run`
  のフラグを渡します: `testscript src -- --allow-read`
- 失敗があれば exit code 1。

ライブラリとしても使えます: `import { testscript } from "./mod.ts"`（`mod.ts` の
JSDoc 参照）。

## 構成

```
Deno (host: I/O と実行)                     Go → Wasm (core: 解析と生成)
─────────────────────────                  ───────────────────────────────
cli.ts / mod.ts                             cmd/testscript-wasm  syscall/js で plan/render を公開
  ファイル収集・読み込み  ──plan(JSON)──▶    internal/extract    typescript-go (TS7) のパーサで AST 解析
                                             internal/jsdoc      JSDoc → 説明/タグ/コードブロック
  各ジョブを                ◀──jobs──        internal/testblock  `(args): expected` のパース
  deno run --check で実行                    internal/plan       実行用プログラム生成・行番号マップ
  stdout/stderr 収集      ──render(JSON)──▶  internal/report     HTML 生成 (goldmark で Markdown)
  test.html 書き出し      ◀──HTML──
```

- **TS7 (typescript-go) の利用**: typescript-go は全パッケージが `internal/`
  配下で、通常は外部から import できません。 `tsshim/` に
  `github.com/microsoft/typescript-go/shim/testscript`
  というモジュールパスの小さなモジュールを置き、 `replace` で参照することで Go
  の internal 制約を満たしています（型エイリアスと関数変数のみ）。
- **Wasm**: `GOOS=js GOARCH=wasm` でビルドし、gzip したもの
  (`lib/testscript.wasm.gz`, 約 4MB) を同梱。 ホストは `DecompressionStream`
  で展開して読み込むので、ローカルでも JSR(https) 経由でも動きます。
  - `html/template` は使っていません。reflect の `MethodByName`
    が使われるとリンカのデッドコード除去が効かなくなり、 TypeScript AST
    の全メソッドが残って 15MB → 60MB に膨らむためです。
- Wasm からはプロセスを起動できないので、スニペットの実行はホスト (Deno)
  が担当します。 実行用ファイルはドキュメント対象ファイルと同じディレクトリに
  `.testscript-<pid>-<job>.ts` として一時的に書き、終了後に削除します（相対
  import をそのまま解決させるため）。

## 開発

必要なもの: Go 1.27+, Deno 2.x

```sh
deno task build   # Wasm をビルドして lib/testscript.wasm.gz を更新
deno task check   # go vet / go test / deno check / deno test
deno task test    # example/ のレポート (test.html) を生成
```

`lib/wasm_exec.js` は Go 配布物 (`$(go env GOROOT)/lib/wasm/wasm_exec.js`)
のコピーです (BSD-style license, The Go Authors)。

## 現状の制約 (MVP)

- 型チェックは Deno 同梱の TypeScript で行います（TS7 は解析のみに使用）。
- `export * from "..."` で再エクスポートされた名前は自動 import されません。
- `test` ブロックはインスタンスメソッド・非 export
  関数に使えません（エラーとして報告）。
- 1 コードブロック = 1 `deno run`
  プロセスなので、例が多いと起動コストがかかります。
- Windows のパスは未検証です。
- Go モジュールとしての利用（`go install` など）は想定していません（`tsshim` を
  `replace` で参照しているため）。配布は JSR のみです。

## License

[MIT](LICENSE)
