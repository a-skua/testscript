# MVP の状態と動作確認メモ

最終更新: 2026-12-06（ブランチ `feat/mvp`）

## 開発時の環境

| ツール | バージョン |
| --- | --- |
| Go | 1.27.3 (darwin/arm64) |
| Deno | 2.9.8（同梱 TypeScript 6.0.3） |
| Node.js | 24.0.1（Node.js 対応の確認時。Deno は 2.8.2） |
| tsc (npm `typescript`) | 7.0.2 / 5.9.3（Node.js 対応の確認時） |
| typescript-go | v0.0.0-20260820064610-89d5d5b2849a |
| goldmark | v1.8.7 |

## 別の端末での動作確認手順

```sh
git clone git@github.com:a-skua/testscript.git
cd testscript
git switch feat/mvp
```

### 1. 実行だけ確認する（必要なのは Deno だけ）

ビルド済みの Wasm を `lib/testscript_wasm.ts`（gzip + base64）としてコミットしてあるので、Go がなくても動きます。

```sh
deno task test        # example/ を対象にして test.html を生成
open test.html        # macOS の場合
deno test -A          # Deno 側のテスト（結合テストを含む）
```

期待する結果:

```
ok | 10 passed | 0 failed | 1 ignored; test cases: 17 passed, 0 failed | 1 file(s)
```

### 2. 一式を確認する（Go 1.27+ も必要）

```sh
deno task build       # Wasm を再ビルドして lib/testscript_wasm.ts を更新
deno task check       # go vet / go test / deno check / deno test
deno task test
```

- 初回の `go` 実行でモジュールをダウンロードするので、ネットワークが必要です。
- `deno task build` の `-buildvcs=false` と `-n` 付き gzip は再現性のため（同じソース・同じ Go なら同じ `lib/testscript_wasm.ts` になることを確認済み）。ただし Go のバージョンが違うと wasm 自体が変わるので、差分が出るのは想定内です。

### 3. 失敗時の表示を確認する

失敗する例を含むファイルを作って実行すれば、失敗の表示を確認できます（下はそのまま使える例）。

````ts
/**
 * ```test
 * (1, 2): 3
 * (2, 2): 4
 * (1 2): 3
 * ```
 *
 * ```ts
 * const n: string = add(1, 2);
 * ```
 */
export function add(a: number, b: number): number {
  return a + b + (a > 1 ? 1 : 0);
}
````

```sh
deno run -A cli.ts -o /tmp/fail.html path/to/that/dir
```

### 4. Node.js で確認する（Node.js 22.18+ と TypeScript 5.0+ が必要）

```sh
npm i -D typescript      # tsc がない場合（PATH に新しい tsc があれば不要）
deno task test:node      # example/ を Node.js で実行
TESTSCRIPT_TSC=./node_modules/.bin/tsc deno test -A   # Node.js 向けテストも含めて実行
```

期待する結果は 1. と同じ（`10 passed | 0 failed | 1 ignored; test cases: 17 passed`）。

### 5. JSR 経由を想定した確認（任意）

リポジトリのルートを HTTP で配信して、リモート URL から実行します。2026-12-06 時点の macOS では動作を確認済みです。

```sh
python3 -m http.server 8766 --bind 127.0.0.1 &
deno run -A --reload=http://127.0.0.1:8766 http://127.0.0.1:8766/cli.ts -o /tmp/remote.html example
```

公開前のチェック: `deno publish --dry-run --allow-dirty`（2026-12-06 時点で通過）

## 未確認・未決定のこと

- [ ] **Windows / Linux での動作**: パスの扱い（`resolvePath`）は POSIX しか確認していません。
- [ ] **サードパーティのライセンス表記**: Wasm には typescript-go (Apache-2.0)、goldmark (MIT)、Go ランタイム (BSD) が入っています。JSR に公開する前に、`THIRD_PARTY_NOTICES` などを同梱するか決めること。
- [ ] **型チェックに TS7 を使うか**: 今は Deno 同梱の TypeScript で型チェックしていて、TS7 は解析にしか使っていません。
- [ ] **Node.js から JSR パッケージとして使う**: Wasm は `import` で読む `lib/testscript_wasm.ts` に埋め込んだので、npm 互換の tarball（「エントリポイントから reachable なコード」が入る）にも含まれるはずですが、JSR に公開していないので未確認です。
- [x] **Node.js 向けの CLI 配布**: JSR には npm の `bin` を配る仕組みがありません（2026-12 時点。jsr-io/jsr#157 が open、`bin` を足す PR jsr-io/jsr#284 は未マージ）。当面は `node node_modules/@a-skua/testscript/cli.js` を直接実行してもらう方針（2026-12-06 決定）。今回は Node.js で動くことの確認（clone して `node cli.ts`）までにとどめています。
- [ ] **Node.js の古いバージョン**: 確認したのは 24.0.1 のみ。22.18+ / 23.6+ で動く想定（type stripping が既定で有効になったバージョン）ですが未確認です。
- [ ] **Node.js でのサンドボックス**: 例は権限の制限なしで実行されます。`--permission` を既定にするかは未決定です。
- [ ] **`main` へのマージ**: `feat/mvp` はまだマージしていません。
- [ ] **Go モジュールとしての利用は想定外**: `tsshim` を `replace` で参照しているので、`go install github.com/a-skua/testscript/...@latest` は失敗します。配布は JSR（Wasm 同梱）だけの想定です。pkg.go.dev に `tsshim` が載らないことは確認済み（proxy は 404）。

## 既知の制約

README の「現状の制約 (MVP)」を参照してください。
