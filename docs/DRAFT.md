# testscriptとは

AI時代のテストとドキュメントは一式であってほしい．
e.g. コード全文は読まなくなった代わりにAPIとテスト何やってるかは見ている

Denoに`deno test --doc`というドキュメントテストがあり，これはJSDocに記載しているコードブロックを実行し，エラーが発生しないことをテストしている
e.g. https://github.com/a-skua/core.js/blob/7d3b5256b349383b849e2d75626f12d2f609cc2c/option.ts#L348-L360

## Want

JSDocにテストを書き，そのテスト結果を含めたドキュメントを生成したい
e.g. `test`と実行したら，`test.html`が生成される

テストで受け入れるコードブロックは3つ，
1. `js` (JavaScript)
2. `ts` (TypeScript)
3. `test` (引数と戻り値を列挙したもの
   ```ts ignore
   function foo(a: number, b: number): number {
     return a + b;
   }
   ```
   このような関数があった場合，次のようなコードブロックをテストとして受け入れる
   ```test ignore
   (1, 2): 3
   (3, 4): 7
   ```
   `(引数に渡す値): (期待する戻り値)`の形式で書くと，`foo(1, 2)`が`3`を返すことをテストする
   テスト結果は`test.html`に出力される

また，`ts`や`js`を実行したときの標準出力も`test.html`に出力される

## 実装案

1. ts v7からGoで実装されているため，GoからAST関連のAPIにアクセスできないか
2. Goで実装し，JSRで配布できるよう，Wasmにコンパイルすることを想定する
3. 最新のGoとTSを活用すること
