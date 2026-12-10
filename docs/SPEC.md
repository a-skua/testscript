# testscript 仕様 (SPEC)

確定している仕様とアーキテクチャをまとめたもの。構想は [DRAFT.md](DRAFT.md) を参照。

- 対象バージョン: `0.1.2`
- この文書に書いていないこと・「未決定」と書いたことは仕様ではない

## 1. 目的

JSDoc に書いたコードブロックをテストとして実行し、ドキュメントとテスト結果を 1
つのレポート（HTML）にまとめる。結果だけを JSON で出力することもできる。

## 2. 入力

### 2.1 対象ファイル

- パス（ファイル / ディレクトリ）を任意個受け取る。省略時はカレントディレクトリ。
- すべての対象ファイルが 1 つのレポートにまとまる。
- ディレクトリを走査するときの規則:
  - 対象拡張子: `.ts` `.tsx` `.mts` `.js` `.jsx` `.mjs`
  - 除外: `*.d.ts`、`*_test.*` / `*.test.*`、`.testscript-*`、`.`
    で始まるファイル・ディレクトリ、`node_modules` / `vendor` / `coverage`
  - 同じディレクトリ内は名前順
- **明示的に指定したファイルは拡張子・除外規則に関係なく対象になる。**

### 2.2 ドキュメントの単位

- `@module` を含むファイル先頭の JSDoc → モジュールのドキュメント（表示名
  `(module)`）
- 宣言に付いた JSDoc → シンボルのドキュメント。種類は function / class / method /
  property / constructor / getter / setter / interface / type / enum / namespace /
  variable
- シンボル名の表記: `foo`、`Point`、`Point.origin`（static）、`Point#norm`
  （インスタンス）

### 2.3 実行されるコードブロック

| info の言語                | ジョブ種別 | 成功条件                           |
| -------------------------- | ---------- | ---------------------------------- |
| `ts` `typescript` `tsx`    | snippet    | 型チェックを通り、exit code 0      |
| `js` `javascript` `jsx`    | snippet    | exit code 0                        |
| `test`                     | cases      | 全ケースで戻り値が期待値と等しい   |

- info に `ignore` 属性（例: `` ```ts ignore ``）があれば実行しない（ignored）。
- それ以外の言語（`sh` など）は表示のみ。
- 1 コードブロック = 1 ジョブ = 1 プログラム。

### 2.4 snippet

- 対象モジュールの export がすべて自動で import される（`deno test --doc`
  と同じ）。スニペット自身が同名を import / 宣言していればそちらを優先。
- 型だけの export は TS では `import { type X }` として import し、JS では
  import しない。default export は snippet には自動 import されない（`test`
  ブロックの対象が default export の場合だけ内部名で import する）。
- `export * from` で再エクスポートされた名前は自動 import されない。
- stdout / stderr はレポートに載る。

### 2.5 `test` ブロック

- 1 行 1 ケース: `(引数): 期待値`。引数・期待値は任意の JS/TS 式。
- `//` で始まる行はコメント。
- 戻り値が Promise なら await してから比較。
- 期待値が `throws` なら、例外を投げる（reject する）ことを期待する。
- 比較は deep equal（プロトタイプ、Map、Set、Date、RegExp、URL、
  ArrayBuffer、NaN を考慮。Map のキーと Set の要素も構造で比較）。
- 対象: export された関数、関数を代入した export 変数、export されたクラスの static
  メソッド。インスタンスメソッドと非 export 関数は対象外（ブロックのエラー）。
- 構文エラーの行はその行だけ caseErrors として報告し、他のケースは実行する
  （ブロックは失敗）。
- 型エラーがあっても各ケースを実行して結果を表に出す（ブロックは失敗）。

### 2.6 `pretest`

- `ts` / `js` ブロックの info に `pretest` 属性（例: `` ```ts pretest ``）があれば、
  単独では実行せず、`test` ブロックのプログラムの先頭（ケースの前）に入れる。
- 範囲: 同じ JSDoc のすべての `test` ブロック。`@module` の JSDoc ならそのファイルの
  すべての `test` ブロック。`ts` / `js` ブロックには影響しない。
- 順序: `@module` の `pretest` → シンボルの `pretest`（それぞれ書いた順）→ ケース。
- 実行は `test` ブロックごとに 1 回。
- `pretest` の import / 宣言は、対象モジュールの export の自動 import より優先する。
  対象の関数と同じ名前を宣言しても、呼び出すのは対象の関数。
- 複数の `pretest` が同じ名前を宣言したらエラー。
- 使わない名前があってもよい（`noUnusedLocals` でもエラーにしない）。
- 構文エラー・名前の重複・型エラー・例外は、それを使う `test` ブロックの失敗とし、
  `pretest` の行番号で報告する。型エラーだけならケースは実行する（2.5 と同じ）。
- 使う `test` ブロックがない `pretest` はエラー。`ignore` 付きの `test` ブロックも
  「使う」に数える。
- 常に TypeScript として扱う。`tsx` / `jsx` の `pretest` はエラー。
- `ignore` も付いていれば ignored とし、`test` ブロックに入れない。
- レポートには表示するが、件数と JSON には含めない（`pretest` 自体のエラーと
  ignored を除く）。

## 3. アーキテクチャ

```
Host (Deno / Node.js)                       Core (Go → Wasm)
──────────────────────                      ──────────────────────────
cli.ts / mod.ts                             cmd/testscript-wasm  syscall/js で plan / render を公開
  ファイル収集・読み込み ──plan(inputs)──▶   internal/extract    typescript-go のパーサで AST 解析
                                             internal/jsdoc      JSDoc → 説明 / タグ / コードブロック
  ジョブを実行 (src/run.ts) ◀──jobs──        internal/testblock  `(args): expected` のパース
                                             internal/plan       実行用プログラム生成・行番号マップ
  結果を収集 ──render(plan, results)──▶      internal/report     HTML / JSON / Markdown 生成
  レポート書き出し ◀──content──
```

### 3.1 責務の分担

- **Core（Go → Wasm）**: 解析、実行用プログラムの生成、集計、レポート生成。純粋な
  計算のみで I/O もプロセス起動もしない。
- **Host（TypeScript）**: ファイル I/O、プロセス起動、並列実行、タイムアウト、出力
  の後処理（行番号の書き換え）。`node:` 組み込みモジュールだけで書き、Deno と
  Node.js の両方で動く。
- 判定（pass / fail）と件数は Core の render が決める。HTML と JSON は同じ集計から
  作るので一致する。

### 3.2 Core

- TypeScript の解析には typescript-go（TS7）のパーサを使う。型チェックには使わない。
- typescript-go の `internal/` を使うため、`tsshim/`
  （モジュールパス `github.com/microsoft/typescript-go/shim/testscript`）を
  `replace` で参照する。そのため Go モジュールとしての配布は想定しない。
- ビルド: `GOOS=js GOARCH=wasm`、`-trimpath -buildvcs=false -ldflags='-s -w'`。
  gzip → base64 にして `lib/testscript_wasm.ts` に埋め込み、`import`
  で読む。ホストは `DecompressionStream` で展開する。同じソース・同じ Go なら同じ
  成果物になる（再現可能ビルド）。
- `html/template` は使わない（reflect によりデッドコード除去が効かなくなるため）。

### 3.3 ジョブ

Core が返すジョブ（`Job`）:

| フィールド | 内容                                                         |
| ---------- | ------------------------------------------------------------ |
| `id`       | `job1`, `job2`, …                                            |
| `dir`      | プログラムを書くディレクトリ（ドキュメント対象と同じ）       |
| `ext`      | プログラムの拡張子                                           |
| `code`     | プログラム本体                                               |
| `lines`    | 生成コードの行 → ドキュメントの行の対応                      |
| `kind`     | `snippet`（exit code で判定）/ `cases`（結果行を出力）       |
| `file` `line` | ブロックの位置                                            |

- プログラムはドキュメント対象と同じディレクトリに
  `.testscript-<pid>-<乱数>-<jobid><ext>` として書き、実行後に削除する（相対 import を
  そのまま解決させるため）。
- `cases` ジョブの比較や結果の出力は、別のモジュール（harness、
  `internal/plan/harness.ts`）が行う。`cases` ジョブのあるディレクトリごとに
  `.testscript-<pid>-<乱数>-harness<ext>` として書き、各プログラムから import する。
  同じファイルに置くと、対象モジュールの export や `pretest` の宣言（`Record` や `Map`
  など）が harness の使うグローバルを隠してしまうため。
- `cases` ジョブは `\x00testscript:result:` に続けて、結果を 1 行の JSON で出力する。
- 生成プログラムは Deno と Node.js の両方で動くように作る。

### 3.4 実行（ランタイム）

- ランタイムは `deno` か `node`。既定は **testscript 自身を動かしているランタイム**
  （`Deno` グローバルがあれば deno、なければ node）。
- 実行ファイル: ホストと同じランタイムならホスト自身の実行ファイル
  （`process.execPath`）、異なれば PATH 上の `deno` / `node`。
- 子プロセスの環境変数は `NO_COLOR=1` を付け、`FORCE_COLOR` を消す。

**型チェック（共通）**

- 型チェックは Core（Go / TS7）では行わない。ランタイム側の型チェッカー（deno は
  同梱の TypeScript、node は利用者の tsc）が行う。`--no-check` で無効にできる。
- 全ジョブのプログラムを書き出してから、まとめて 1 回型チェックし、エラーを
  生成ファイルごとに振り分ける。その後、各ジョブを型チェックなしで実行する。
- 振り分けられない出力がある場合（ドキュメント対象のファイル自体の型エラー、
  型エラー以外のエラー、型チェッカーが受け付けないフラグ、タイムアウトなど）は、
  まとめた結果を使わず、各ジョブの実行時に個別に型チェックする（結果は同じ）。
- まとめた型チェックの制限時間は「1 例の制限時間 × プログラム数」。
- 型エラーのある snippet は実行しない。cases は型チェックなしで実行し、各ケースの
  結果を出す（ブロックは失敗）。

**deno**

- 型チェック: `deno check --quiet [flags] <files...>` を cwd で 1 回。flags から
  権限フラグ（`--allow-*` `--deny-*` `-A` など、`deno check` が受け付けない）を
  除く。
- 実行: `deno run --no-check --quiet --no-prompt [flags] <file>`。権限は付けない。
  必要なら `--` 以降で渡す。
- 個別に型チェックする場合は `deno run --check`。`cases` が型エラーで失敗したら
  `--no-check` で再実行する。

**node**

- 要件: Node.js 22.18+ / 23.6+（type stripping）。TS / JS はそれぞれ `.mts` /
  `.mjs` で書き、`package.json` の `type` に関係なく ES Module として動かす。
- 型チェック: `tsc`（5.0 以上）。探索順は `--tsc` → 最寄りの
  `node_modules/.bin/tsc` → PATH の `tsc`。見つからない・古い場合はエラーで終了
  （exit 2）。TypeScript のジョブがなければ tsc は不要。
- ドキュメント対象のディレクトリごとに一時 tsconfig を作って `tsc -p` を 1 回
  実行する（ディレクトリ単位の並列数は `-j`）。tsconfig は最寄りの
  `tsconfig.json` を `extends` する。なければ `strict` + `esnext` +
  `moduleResolution: bundler`（`@types/node` があれば `types: ["node"]`）。
- サンドボックスなし。
- `tsx` / `jsx` は実行できない。type stripping で消せない構文は動かない。

### 3.5 並列実行・タイムアウト

- 並列数の既定は `min(8, availableParallelism())`（`-j` で変更）。
- 1 ジョブの制限時間の既定は 60000 ms。超えたら SIGKILL し、exit code 124 として
  失敗扱い。

### 3.6 出力の後処理

- ANSI エスケープ、Deno の `info:` / `hint:` 行、Node.js のフッタと
  `node:internal` と harness のスタックフレームを除去する。
- 生成プログラムの位置（`file:///…/.testscript-…:L:C`、tsc の `(L,C)`）を
  ドキュメントの `path:line:col` に書き換える。

## 4. 出力

### 4.1 形式

- `html`: ドキュメント（Markdown は goldmark でレンダリング）と結果。既定。
  - `test` ブロックの表では、長い呼び出しと期待値を配列・オブジェクトの要素と引数の
    区切りで改行して表示する。空白と改行以外は変えない。要素の間にコメントがある
    ものなど、改行できない部分はそのまま表示する。
  - `ts` / `js` / `tsx` / `jsx` / `test` のコード、宣言のシグネチャ、`test` ブロックの
    表（呼び出し・期待値・実際の値）は、コメント・キーワード・数値・文字列を色分け
    する。色分けは Core が行い、レポートに JavaScript は入れない。
- `json`: 結果のみ。出力先が `.json` で終わる場合の既定。
- 既定の出力先: `test.html` / `test.json`。

### 4.2 JSON

- `version: 1`。非互換な変更のときだけ上げる。
- 構造は README の「JSON 出力」を正とする（`meta` / `status` / `summary` /
  `files[].blocks[]` / `failures[]`）。
- `status`: `pass` | `fail` | `""`（実行対象なし）。

## 5. CLI

```
testscript [options] [paths...] [-- flags for each "deno run" / "node"]
```

| オプション            | 内容                                   |
| --------------------- | -------------------------------------- |
| `-o, --output <file>` | 出力先                                 |
| `-f, --format <name>` | `html` / `json`                        |
| `-r, --runtime <name>`| `deno` / `node`                        |
| `--no-check`          | TypeScript の例を型チェックしない      |
| `--tsc <path>`        | node で使う tsc                        |
| `-j, --jobs <n>`      | 並列数                                 |
| `--timeout <ms>`      | 1 例あたりの制限時間                   |
| `--title <text>`      | レポートのタイトル                     |
| `-q, --quiet`         | 失敗とサマリだけ表示                   |
| `-h, --help`          | ヘルプ                                 |

- `--` 以降はすべてランタイムのフラグとして各プロセスに渡す。
- exit code: `0` 全成功 / `1` 失敗あり / `2` 引数エラー・実行環境のエラー。

## 6. ライブラリ API

`mod.ts` の `testscript(options): Promise<Report>`。オプションは CLI と対応する
（`paths` `output` `format` `cwd` `runtime` `runtimeFlags` `check` `tsc`
`concurrency` `timeoutMs` `title` `onResult`）。`output: ""` ならファイルを書かない。

## 7. 配布

- JSR（`@askua/testscript`、exports: `.` → `mod.ts`、`./cli` → `cli.ts`）のみ。
- Wasm は `lib/testscript_wasm.ts` に埋め込むので、追加のファイル取得は不要。
- `lib/` は生成物でコミットしない（`deno task build`）。Wasm に含まれるソフトウェアの
  ライセンスは `lib/THIRD_PARTY_NOTICES.txt` として同梱する。
- 公開はタグの push で行う（[PUBLISH.md](PUBLISH.md)）。
- Node.js 向けの `bin` は配らない。`node node_modules/@askua/testscript/cli.js`
  を直接実行してもらう（2026-12-06 決定。JSR が `bin` に対応していないため:
  jsr-io/jsr#157）。

## 8. 既知の制約

- 型チェックに TS7 は使っていない（Deno 同梱 TS / 利用者の tsc）。
- 1 コードブロック = 1 実行プロセス（型チェックはまとめて行う）。
- 型チェックをまとめて行うため、`declare global` などのグローバルな宣言はほかの
  例にも見える。
- Windows のパスは未検証。
- Node.js でのサンドボックス（`--permission`）を既定にするかは未決定。
