# 設定の例 (CONFIGURATION)

よく使う設定の例。`ts` の例はすべて `deno task check:self` で実行して確かめている。
各オプションの意味は [JSR のドキュメント](https://jsr.io/@askua/testscript/doc)
（仕様）を参照。

## 設定の置き場所

設定ファイルはまだない（[#30](https://github.com/a-skua/testscript/issues/30)）。
次のどちらかに書く。

| 置き場所 | 向いている場合 |
| --- | --- |
| タスク（`deno.json` / `package.json`）から CLI を呼ぶ | オプションが少ない |
| `testscript()` を呼ぶスクリプト | `server` を使う、条件で設定を変える、結果を加工する |

`server` はコマンドラインから指定できないので、スクリプトに書く。

## タスクから呼ぶ

Deno では `deno.json` に書く。`--` の後は、例を実行する `deno run` に渡る。

```jsonc
{
  "tasks": {
    "doc": "deno run -A jsr:@askua/testscript/cli src README.md -- --allow-read"
  }
}
```

Node.js では `package.json` に書く。`"type": "module"` と TypeScript が必要。

```jsonc
{
  "type": "module",
  "scripts": {
    "doc": "node node_modules/@askua/testscript/cli.js src README.md"
  }
}
```

## スクリプトに書く

`testscript()` は例が失敗しても reject しない。CI で失敗させるには、終了コードを
自分で設定する。

```ts
import process from "node:process";
import { testscript } from "@askua/testscript";

const { summary, failures } = await testscript({
  paths: ["example/math.ts", "example/math.md"],
  output: "", // レポートを書かない。省略すると test.html
  title: "math",
  timeoutMs: 10_000, // 1 つの例の制限時間
});

for (const f of failures) console.error(`${f.file}:${f.line} ${f.message}`);
console.log(summary.failed);
if (summary.failed > 0) process.exitCode = 1;
```

## 例に権限を与える

Deno では、例は権限なしで動く。必要な権限だけを `runtimeFlags` で与える。

```ts
import process from "node:process";
import { testscript } from "@askua/testscript";

const { summary } = await testscript({
  paths: ["example/math.ts"],
  output: "",
  runtimeFlags: ["--allow-read=example", "--allow-env=HOME"],
});
console.log(summary.failed);
if (summary.failed > 0) process.exitCode = 1;
```

Node.js では権限の制限はなく、`runtimeFlags` は `node` のフラグになる。

## カバレッジを取る

`--coverage` を付けると、例が対象のファイルの何行を実行したかがレポートに載る。
Deno でも Node.js でも使える。

```sh
deno run -A jsr:@askua/testscript/cli --coverage src
```

- 全体・ファイル・宣言ごとに、実行された行の割合を出す。宣言には、どの例も実行
  しなかった行も書く。
- JSON のレポートでは、全体とファイルに `coverage`（`lines`・`covered`、ファイル
  には `notRun`）が付く。
- Deno と Node.js では数える行が少し違う。Deno はブロックを閉じる行なども数える。

CI でカバレッジが下がったら失敗させるには、`--min-coverage` に下限のパーセントを
渡す。`--coverage` も付いたことになる。

```sh
deno run -A jsr:@askua/testscript/cli --min-coverage 80 src
```

- 全体の実行された行の割合が下限より小さいと、終了コードが 1 になる。例が失敗した
  ときと同じ。
- 割合は、表示のように切り捨てずに比べる。1000 行中 795 行なら表示は `79%` だが、
  `--min-coverage 79.5` で通る。
- どのファイルも実行されなかった（`coverage: no file ran`）ときも失敗にする。
- ファイルごとの下限はない。コマンドラインだけのオプションで、`testscript()` を
  呼ぶスクリプトでは `coverage`（`lines`・`covered`）を見て判定する。

行ごとに見たいときや、CI のツールに渡したいときは、Deno なら `deno coverage`
を直接使える。`DENO_COVERAGE_DIR` を設定すると、testscript が起動する
`deno run` がそれぞれカバレッジを書く。

```sh
DENO_COVERAGE_DIR=coverage deno run -A jsr:@askua/testscript/cli src
deno coverage coverage --exclude='\.testscript-'
```

- `--exclude` で、testscript が生成して実行後に消すプログラムを除く。除かないと、
  そのソースが見つからないという警告が出る。
- JSR から実行した testscript 自身は、リモートのモジュールなので集計されない。
  ローカルの `cli.ts` を実行するときは、`--include=src/` などで対象を絞る。
- 行ごとに見るには `deno coverage coverage --html`、CI のツールに渡すには `--lcov`。
- `--coverage` と一緒に使うと、`DENO_COVERAGE_DIR` は testscript が一時ディレクトリ
  に置き換えるので、指定したディレクトリには書かれない。
- `--` の後に `--coverage=coverage` を渡しても取れるが、型チェックをまとめて
  行えなくなり、例ごとに型チェックするので遅くなる。

## サーバーを起動してから実行する

API のドキュメントの例を、起動したサーバーに対して実行する。動く例は
[example/server](../example/server) にあり、次のように実行できる。

```sh
deno run -A example/server/testscript.ts
```

```ts
import process from "node:process";
import { testscript } from "@askua/testscript";

const { summary, failures } = await testscript({
  cwd: "example/server",
  paths: ["api.md"],
  output: "",
  runtimeFlags: ["--allow-net=127.0.0.1:4321"],
  server: {
    command: "deno run --allow-net=127.0.0.1:4321 server.ts",
    url: "http://127.0.0.1:4321/health",
    reuseExisting: !process.env.CI,
    timeoutMs: 30_000,
  },
});
console.log(summary.passed, failures);
if (summary.failed > 0) process.exitCode = 1;
```

- `command` は `cwd` で実行される。終了せずに動き続けるコマンドにする。例えば
  `docker compose up` は使えるが、すぐに終わる `docker compose up -d` は使えない。
- `url` は 500 未満を返せば準備完了になる。404 も含むので、パスの間違いに注意する。
- `reuseExisting: !process.env.CI` にすると、手元では起動済みの開発サーバーを使い、
  CI では必ず新しく起動する。
- 例は並列に動く。同じデータを書き換える例があるなら `concurrency: 1` にする。
- テストデータの準備は `command` に含める（例: `"npm run seed && npm run dev"`）。

## 結果を JSON で受け取る

`format: "json"` にすると、ツールや AI エージェントで扱いやすい。

```ts
import process from "node:process";
import { testscript } from "@askua/testscript";

const { content } = await testscript({
  paths: ["example/math.ts"],
  format: "json",
  output: "",
});
const report = JSON.parse(content);
console.log(report.status, report.summary);
if (report.summary.failed > 0) process.exitCode = 1;
```

CLI では、出力先を `.json` にするだけでよい。

```sh
deno run -A jsr:@askua/testscript/cli -o test.json src
```

## GitHub Actions で PR の変更に印を付ける

`pull_request` では、マージ後のコミットが checkout される。その 1 つ目の親がベース
なので、`git diff HEAD^1 HEAD` が PR の変更になる。

```yaml
name: Report
on: pull_request
permissions:
  contents: read
jobs:
  report:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
        with:
          fetch-depth: 2 # ベースのコミットも取得する
      - uses: denoland/setup-deno@v2
      - run: git diff HEAD^1 HEAD | deno run -A jsr:@askua/testscript/cli --diff - -o test.html src
      - uses: actions/upload-artifact@v7
        if: ${{ !cancelled() }} # 例が失敗してもレポートを残す
        with:
          name: test-report
          path: test.html
```
