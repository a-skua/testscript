# testscript の設計 (ARCHITECTURE)

内部の設計と、その理由・決定の記録。構想は [DRAFT.md](DRAFT.md) を参照。

- **利用者から見た動作（仕様）は JSDoc に書く。** `mod.ts` と `cli.ts`
  のモジュールのドキュメントが仕様で、[JSR](https://jsr.io/@askua/testscript/doc)
  に表示される。そこに書いていないことは仕様ではない。
- 仕様は JSDoc の `test` / `ts` ブロックにして、`deno task check:self`
  で検証する。
- 失敗するときの動作も、失敗を受け取る側の例として JSDoc に書く。例えば、失敗する
  例のあるファイルを `testscript` に渡して `failures` を表示する、実行できない
  オプションで拒否されたメッセージを表示する、など（2026-12-26 決定。失敗の扱いも
  仕様として読めるようにし、`check:self` のカバレッジを 100% に近づけるため）。
  `src/` の内部の動作は、その宣言の JSDoc に書く。JSR のページに出るのは `mod.ts`
  と `cli.ts` だけ。
- ただし失敗の例は結果を表示するだけで、判定はしない。また、`check:self`
  は判定そのものが壊れると自分のテストも通ってしまう。比較・失敗の検出・タイムアウト
  は、引き続き `mod_test.ts`、`example/failing.ts` と Go のテストで確認する。
- `check:self` には Node.js 22.18+ と tsc 5.0+ も要る。Node.js で実行する例がある
  ため。
- `test` ブロックの構文の細かい規則は [TEST_BLOCK.md](TEST_BLOCK.md) に書く。Core
  に行を渡した結果を `test` ブロックの表にしたもので、`check:self` で検証する。
  Go のテストより読みやすく、`@module` のドキュメントに載せるには細かすぎるため。
  表そのものを Core が読むので、行が黙って消えるような壊れ方は検出できない。それは
  `internal/testblock` の Go のテストで確認する。
- 設定の例は [CONFIGURATION.md](CONFIGURATION.md) に書く。`check:self` は `docs/` と
  `README.md` をすべて対象にするので、実行しない例には `ignore` を付ける。
- 起こる順番が決まっていない設計（並列実行と後片付け、`exec`
  が結果を返すこと、サーバーの停止）は [MODELS.md](MODELS.md)
  でモデルにして、起こりうる順番を `check:self` で総当たりに調べる。設計を
  変えるときは、モデルも合わせて変える。
- この文書には、利用者が知らなくてよいことを書く。

## 1. 構成

```
Host (Deno / Node.js)                       Core (Go → Wasm)
──────────────────────                      ──────────────────────────
cli.ts / mod.ts                             cmd/testscript-wasm  syscall/js で plan / render を公開
  ファイル収集・読み込み ──plan(inputs)──▶   internal/extract    TypeScript 7 のパーサで AST 解析
                                             internal/jsdoc      JSDoc / Markdown → 説明 / タグ / コードブロック
  ジョブを実行 (src/run.ts) ◀──jobs──        internal/testblock  `[name](args): expected` のパース
                                             internal/plan       実行用プログラム生成・行番号マップ
  結果を収集 ──render(plan, results)──▶      internal/report     HTML / JSON / Markdown 生成
                                             internal/diff       unified diff の変更行
  レポート書き出し ◀──content──
```

| Host のファイル | 役割                                                         |
| --------------- | ------------------------------------------------------------ |
| `mod.ts`        | ライブラリ API。ファイル収集、ジョブの実行の流れ             |
| `cli.ts`        | CLI。引数の解析と表示                                        |
| `src/files.ts`  | 走査の対象にするファイル・ディレクトリ、レポートの形式の既定 |
| `src/run.ts`    | プロセスの起動、型チェック、ランタイムごとの差               |
| `src/server.ts` | 例が使うサーバーの起動、待機、停止                           |
| `src/output.ts` | 出力の後処理（行番号の書き換え）                             |
| `src/wasm.ts`   | Wasm の読み込みと Core の型                                  |

### 1.1 責務の分担

- **Core（Go → Wasm）**: 解析、実行用プログラムの生成、集計、レポート生成。純粋な
  計算のみで I/O もプロセス起動もしない（Wasm からはプロセスを起動できない）。
- **Host（TypeScript）**: ファイル I/O、プロセス起動、並列実行、タイムアウト、出力
  の後処理。`node:` 組み込みモジュールだけで書き、Deno と Node.js の両方で動く。
- 判定（pass / fail）と件数は Core の render が決める。HTML と JSON は同じ集計から
  作るので一致する。

## 2. Core

- TypeScript の解析には TypeScript 7（Go 版の tsc）のパーサを使う。型チェックには
  使わない（型チェックは Deno 同梱の TypeScript か、利用者の tsc）。
- Go のコードは microsoft/TypeScript の `tsc/` にあるモジュール
  `github.com/microsoft/TypeScript/tsc` で、リリースのタグ（`v7.1.2` など）の
  コミットを擬似バージョンで指定する。タグがサブディレクトリのモジュールの形
  （`tsc/v7.1.2`）ではないため。7.0 までの microsoft/typescript-go は閉じられた。
- 全パッケージが `internal/` 配下で、外部から import できない。`tsshim/` に
  `github.com/microsoft/TypeScript/tsc/shim/testscript`
  というモジュールパスの小さなモジュール（型エイリアスと関数変数のみ）を置き、
  `replace` で参照して Go の internal 制約を満たす。そのため Go
  モジュールとしての配布（`go install` など）は想定しない。
- TypeScript 7.1 の JS の API（`typescript/sync` など。Go のプロセスと
  MessagePack でやり取りするか、Wasm を読み込む）には移らない（2026-12-26 決定）。
  利用者の `node_modules` に 7.1 があるとは限らず、ネイティブのバイナリは Deno
  の権限や JSR の配布と合わない。プロトコルにはバージョンがなく、JS 側と Go
  側が同じビルドである必要もある。今の Core は依存なしで動く。
- ビルド: `GOOS=js GOARCH=wasm`、`-trimpath -buildvcs=false -ldflags='-s -w'`。
  gzip → base64 にして `lib/testscript_wasm.ts` に埋め込み、`import`
  で読む。ローカルでも JSR 経由でも、npm 互換レイヤーやバンドラ経由でも、ファイルの
  置き場所に関係なく一緒に配られる。ホストは `DecompressionStream` で展開する。
  - 同じソース・同じ Go なら同じ成果物になる（再現可能ビルド）。`-buildvcs=false`
    を付けないと、Go がコミットハッシュと dirty フラグを埋め込むので、コミットする
    たびに Wasm が変わる。
  - `html/template` は使わない。reflect の `MethodByName`
    が使われるとリンカのデッドコード除去が効かなくなり、TypeScript AST
    の全メソッドが残って 15MB → 60MB に膨らむため。
- HTML の色分けは Core が行い、レポートに JavaScript は入れない。
- 変更箇所の表示（`--diff`）: Host は diff のテキストを読むだけで、解析と
  照合は Core（`internal/diff`）が行う。testscript から git などは実行しない
  （VCS に依存せず、Core が純粋な計算のままになる）。diff のパスはどこで作った
  かで基準が違い、`a/` `b/` の有無も道具によるので、ファイルの絶対パスの末尾と
  照合する。

## 3. ジョブ

Core が返すジョブ（`Job`）:

| フィールド    | 内容                                                   |
| ------------- | ------------------------------------------------------ |
| `id`          | `job1`, `job2`, …                                      |
| `dir`         | プログラムを書くディレクトリ（ドキュメント対象と同じ） |
| `ext`         | プログラムの拡張子                                     |
| `code`        | プログラム本体                                         |
| `lines`       | 生成コードの行 → ドキュメントの行の対応                |
| `kind`        | `snippet`（exit code で判定）/ `cases`（結果行を出力） |
| `file` `line` | ブロックの位置                                         |

- 1 コードブロック = 1 ジョブ = 1 プログラム。
- プログラムはドキュメント対象と同じディレクトリに
  `.testscript-<pid>-<乱数>-<jobid><ext>` として書き、実行後に削除する（相対 import を
  そのまま解決させるため）。
- `cases` ジョブの比較や結果の出力は、別のモジュール（harness、
  `internal/plan/harness.ts`）が行う。`cases` ジョブのあるディレクトリごとに
  `.testscript-<pid>-<乱数>-harness<ext>` として書き、各プログラムの末尾で import
  する。同じファイルに置くと、対象モジュールの export や `pretest` の宣言（`Record`
  や `Map` など）が harness の使うグローバルを隠してしまうため。
- `cases` ジョブは `\x00testscript:result:` に続けて、結果を 1 行の JSON で出力する。
- `test` ブロックの `name(args): expected` は、名前が named export
  （またはそれで始まるドットつきのパス）かを Core が構文だけで確かめる。メンバーの
  有無や関数かどうかは型チェックと実行に任せる。どの JSDoc
  でも、対象以外の export を呼べる（2026-12-19 決定。クラスや `@module`
  には呼ぶ対象がなく、関数だけ制限すると規則が増えるため）。
- Markdown ファイルは「export のないモジュールの、タグのない `@module`
  コメント」として扱う。`test` が呼べるのは `pretest` で宣言した名前だけ。
  ディレクトリからも `.ts` や `.js` と同じように探す（2026-12-20 決定。種類で
  扱いを変えると、黙って対象から外れて気づきにくいため）。実行を想定していない
  ブロックには `ignore` を付ける。
- 生成プログラムは Deno と Node.js の両方で動くように作る。

## 4. 実行

### 4.1 型チェックをまとめて行う

- 全ジョブのプログラムを書き出してから、まとめて型チェックし、エラーを生成ファイル
  ごとに振り分ける（`parseTypeErrors`）。その後、各ジョブを型チェックなしで実行する。
  ジョブごとに型チェックするよりずっと速い。
  - deno: `deno check --quiet [flags] <files...>` を cwd で 1 回。
  - node: ドキュメント対象のディレクトリごとに一時 tsconfig を作って `tsc -p` を 1 回
    （ディレクトリ単位の並列数は `-j`）。
- 振り分けられない出力がある場合（ドキュメント対象のファイル自体の型エラー、
  型エラー以外のエラー、型チェッカーが受け付けないフラグ、タイムアウトなど）は、
  まとめた結果を使わず、各ジョブの実行時に個別に型チェックする（結果は同じ）。
  - deno では `deno run --check`。`cases` が型エラーで失敗したら `--no-check`
    で再実行して、各ケースの結果を出す。
- まとめた型チェックの制限時間は「1 例の制限時間 × プログラム数」。
- 副作用として、`declare global` などのグローバルな宣言はほかの例にも見える（仕様
  として JSDoc に書いてある）。

### 4.2 ランタイム

- 実行ファイル: ホストと同じランタイムならホスト自身の実行ファイル
  （`process.execPath`）、異なれば PATH 上の `deno` / `node`。
- node では TS / JS をそれぞれ `.mts` / `.mjs` で書き、`package.json` の `type`
  に関係なく ES Module として動かす。

### 4.3 出力の後処理

- ANSI エスケープ、Deno の `info:` / `hint:` 行、Node.js のフッタと
  `node:internal` と harness のスタックフレームを除去する。
- 生成プログラムの位置（`file:///…/.testscript-…:L:C`、tsc の `(L,C)`）を
  ドキュメントの `path:line:col` に書き換える（`src/output.ts` の `tidyOutput`）。

### 4.4 サーバー

`server` オプション（`src/server.ts`）。例の実行中だけサーバーを動かす。

- 型チェックの後に起動する。プログラムを書き終えてからなので、ファイルの変更を監視
  する開発サーバーが、実行中に再起動しない。
- 準備完了は「500 未満の応答」とする。GraphQL のように `GET` には 4xx を返す URL
  も指定でき、起動中のプロキシなどが返す 502 / 503 は待つ。
- サーバーは独立したプロセスグループで動かし、グループごと止める。例と違って
  `ps` に頼らないのは、`ps` のない環境で残ると、次の実行がポートの衝突で失敗する
  ため。代わりに Ctrl+C が届かないので、シグナルを受けて止めてから、同じシグナルを
  自分に送り直す。
- 途中でサーバーが終了したら、残りの例を始めずに全体を失敗させる。残りはどれも接続
  エラーになるだけで、原因はサーバーの出力にあるため。

### 4.5 カバレッジ

`coverage` オプション（`src/coverage.ts`、`internal/coverage`）。

- 例のプロセスに、一時ディレクトリを `DENO_COVERAGE_DIR` / `NODE_V8_COVERAGE`
  として渡す。型チェックのプロセスには渡さない。
- Deno: 実行後に `deno coverage --lcov` を 1 回実行し、その出力（行ごとの回数）を
  そのまま Core に渡す。Deno の記録の位置は、Deno が型を除いて出力したコードの
  もので、元のファイルに戻すにはキャッシュにある出力とソースマップが要る。それを
  Deno 自身に任せる。
- Node.js: V8 の記録（`result` の各関数の範囲）のうち、ドキュメント対象の
  ファイルの分をプロセスごとに Core に渡す。Node.js は型を空白に置き換えて消す
  ので、位置は元のファイルのもの（UTF-16 単位）。Core は TypeScript 7 のパーサで文の
  開始位置を求め、それを含むいちばん内側の範囲の回数を、その文の回数にする。
  関数の宣言は本体の開始位置で数える（宣言そのものは呼ばれなくても実行される
  ため）。関数を代入するだけの変数宣言（`const f = () => …`）も同じ。式が本体の
  アロー関数は、その式も文として数える。クラスのフィールドは、初期値がなくても
  インスタンスを作るときに実行されるので数える。型だけの宣言（`interface`、
  `type`、オーバーロード、`declare`、`abstract` のフィールド、型だけの import /
  export / `import type X = require()`）は数えない。
- Node.js が記録する URL はシンボリックリンクを解決した実際のパスなので、
  ドキュメント対象のパスと実際のパスの両方で照合する。
- 行の回数は、プロセスごとに求めて足す。ランタイムに関係なく、Core は「ファイル
  ごとの、コードのある行とその回数」から全体・ファイル・宣言（`Line` から
  `EndLine` まで）の割合を出す。
- 両者で数える行は少し違う（Deno はブロックを閉じる行なども数える）。揃えるには
  Deno の記録も Core で数える必要があるが、上のとおり出力とソースマップが要る
  ので、今はしない（2026-12-26 決定）。
- どの例も読み込まなかったファイルは、どちらのランタイムでも記録がないので、
  カバレッジを出さない（0% にはしない）。

### 4.6 testscript 自身のカバレッジ

`check:self` を `--coverage` 付きで実行すると（`report.yaml`）、例が実行しない
行が少し残る。どれも例では届かないので、そのままにしている。

- Node.js で testscript を動かしたときだけ通る行（`cli.ts` の `isMain`
  の後半、Node.js から Deno の例を実行するときの版の取得）。`check:self`
  は Deno で測る。
- シグナルを送り直す行（`src/server.ts`）。シグナルで終わったプロセスは、
  カバレッジを記録しない。
- 競合でしか通らない行（タイムアウトで止めようとしたプロセスがすでに終わって
  いた、結果を返した後に `error` が届いた）と、Wasm の Core が起動しなかったとき
  の行。

`report.yaml` は `--min-coverage 97` で実行し、全体が 97% を下回ると失敗する
（2026-12-28 決定）。決めたときは 1168 行中 1149 行（約 98.4%）で、例のない
コードが 17 行増えると下回る（16 行までは通る）。残りの行が例で届くように
なったら上げる。

届かない理由が言えない行は残さない。例を書くか、通らないことが分かればコードを
消す。

## 5. 配布

- JSR（`@askua/testscript`、exports: `.` → `mod.ts`、`./cli` → `cli.ts`）のみ。
  JSR のパッケージページには `mod.ts` のモジュールのドキュメントが README
  の代わりに表示される。
- `lib/` は生成物でコミットしない（`deno task build`）。Wasm に含まれるソフトウェアの
  ライセンスは `lib/THIRD_PARTY_NOTICES.txt` として同梱する。
- 公開は `version` を上げた `main` へのマージで行う（[PUBLISH.md](PUBLISH.md)）。
- Node.js 向けの `bin` は配らない。`node node_modules/@askua/testscript/cli.js`
  を直接実行してもらう（2026-12-06 決定。JSR が `bin` に対応していないため:
  jsr-io/jsr#157）。

## 6. 未決定

- Node.js でのサンドボックス（`--permission`）を既定にするか。
- Windows のパスへの対応（未検証）。
