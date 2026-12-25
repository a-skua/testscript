# 公開手順 (PUBLISH)

JSR に [`@askua/testscript`](https://jsr.io/@askua/testscript) として公開する。

## 決めごと

- **`version` を上げて `main` にマージしたら公開**。`version` のタグがなければ、CI がタグを打って公開する。タグがあれば何もしない。
- タグは手で打たない。手で push しても公開されず、そのバージョンは公開済みとして扱われる。
- タグ名は `deno.json` の `version` と同じ（`0.1.0`。`v` は付けない）。
- 公開は GitHub Actions だけで行い、手元から `deno publish` しない（ビルド環境を揃え、provenance を付けるため）。
- `lib/` は生成物なのでコミットしない。CI が公開のたびにビルドする。

`main` に push すると `.github/workflows/publish.yaml` が順に実行する:

1. **version**: `deno task version` のタグがあるか調べる。あればここで終わり
2. **check**: `deno task check`（PR と `main` への push でも同じものが動く）
3. **tag**: 調べたコミットにタグを打つ。同じ名前のタグがあれば失敗し、動かすことはない
4. **publish**: タグと `version` の一致を確認 → `deno task build` → `deno publish`
5. **release**: GitHub Release を作成

タグから公開までを 1 つの workflow で行うのは、`GITHUB_TOKEN` で打ったタグでは[別の workflow が起動しない](https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/trigger-a-workflow)ため。公開者として JSR に伝わるのは、マージした人になる。

### バージョンの上げ方

[SemVer](https://semver.org/lang/ja/) に従う。互換性の対象は CLI（オプション・exit code）、`mod.ts` の API、`test` ブロックの書式、JSON 出力。HTML の見た目は対象外。

| 変更 | 0.x の間 | 1.0 以降 |
| --- | --- | --- |
| 非互換な変更 | minor | major |
| 機能追加 | patch | minor |
| 修正 | patch | patch |

## 毎回の手順

1. `deno.json` の `version` を上げる PR を作る。
2. マージ前に手元で確認する。

   ```sh
   deno task check          # 下の「自動チェック」をすべて実行
   deno task test           # test.html を目で見る
   deno task test:failing   # test-failing.html を目で見る（exit 1 が正しい）
   ```

   - [ ] `mod.ts` / `cli.ts` の JSDoc（仕様）、README、ARCHITECTURE.md が変更に追従している
   - [ ] `deno task check:publish` で出る公開ファイル一覧に、余計なもの・足りないものがない
3. Check が通ったら `main` にマージする。**ここで公開される。**

4. 公開されたものを、リポジトリの外の空のディレクトリで確認する。

   ```sh
   cat > add.ts <<'TS'
   /**
    * ```test
    * (1, 2): 3
    * ```
    */
   export function add(a: number, b: number): number {
     return a + b;
   }
   TS
   # Deno
   deno run -A jsr:@askua/testscript/cli add.ts
   # Node.js
   npm init -y && npm pkg set type=module && npx jsr add -D @askua/testscript && npm i -D typescript
   node node_modules/@askua/testscript/cli.js add.ts
   # ライセンス表記が npm 互換の tarball にも入っているか（0.1.0 の公開時に確認する）
   ls node_modules/@askua/testscript/lib/THIRD_PARTY_NOTICES.txt
   ```

### 自動チェック (`deno task check`)

次を並列に実行する（`check:go` のように個別にも実行できる）: ビルド、`deno fmt --check`、`deno lint`、`go vet`、`go test`、`deno check`、`deno test`、testscript 自身の JSDoc の例 (`check:self`)、`deno publish --dry-run`。

dry-run は JSR のサーバー側の制限を検査しない。合計・1 ファイルとも上限は 20MB（2026-12-10 確認）で、現在は約 5.2MB。

### 失敗したとき

- **タグを打つ前に失敗**: 一時的なエラーなら Actions で再実行する。修正が必要なら、`main` で直せば、そのマージで公開される。
- **タグを打ってから JSR に公開される前に失敗**: 一時的なエラーなら、**Re-run failed jobs** で再実行する（Re-run all jobs では、タグがあるので何もせずに終わる）。修正が必要なら、タグを消してから（`git push origin :0.1.0`）、`main` に修正をマージする。
- **公開後に問題が見つかった**: 同じバージョンは上書きできない。JSR の画面で yank し、修正した次のバージョンを出す。
- **release だけ失敗**: そのジョブだけ再実行する。

## 初回だけの手順

上から順に行う。

1. [ ] 公開する内容を `main` にマージする。
2. [ ] 下の「public にする前の確認」を済ませ、リポジトリを public にする。JSR は private リポジトリとは連携できない。
3. [ ] <https://jsr.io/new> で `@askua` に `testscript` を作る。
4. [ ] JSR のパッケージの Settings で `a-skua/testscript` を Link し、Description と Runtime Compat（Deno / Node.js）を設定する。
5. [ ] `main` の Publish を Actions で再実行する（`version` は `0.1.0` のまま）。

### public にする前の確認

public にすると、過去のコミットとすべてのブランチ、Issue、PR、Actions のログも見えるようになる。

2026-12-10 に全ブランチの履歴を確認した結果:

- [x] 秘密情報: 代表的なトークン・秘密鍵・パスワードの形式で検索し、該当なし（専用のスキャナは未使用）
- [x] 個人のパス: 履歴のテキストにも、過去にコミットした Wasm の中にもなし
- [x] コミットのメールアドレス: 公開済みの core.js と同じ
- [x] Issue / PR / Release / Actions の secrets / webhook / deploy key: なし
- [x] `GITHUB_TOKEN` の既定の権限: read
- [x] ライセンス: `LICENSE` (MIT)。同梱ソフトウェアの表記は `lib/THIRD_PARTY_NOTICES.txt` に生成

public にする人が行うこと:

- [ ] `docs/DRAFT.md`（構想）と、履歴に残る `docs/STATUS.md`（作業メモ。削除済み）を公開してよいか決める
- [ ] このあと追加したコミットに、見せたくないものがないか確認する
- [ ] GitHub の Description / Topics を設定する

public にした直後に行うこと:

- [ ] Settings → Advanced Security で secret scanning と push protection、Private vulnerability reporting を有効にする
- [ ] Settings → Rules で `main` を保護する（PR と `check` の成功を必須にする）。あわせてタグの更新と削除を自分だけに制限する（作成は CI が行うので制限しない）
- [ ] Settings → Actions で、外部の人の PR からの workflow 実行に承認を必須にする
