# 仕様のモデルを調べる例 (MODEL_CHECKING)

仕様を小さなモデルにして文書に書き、起こりうる順番を総当たりで調べる例。
[TLA+](https://lamport.azurewebsites.net/tla/tla.html) などで行うモデル検査の
考え方を、`test` ブロックで小さく試せる。下の例はすべて testscript で実行して
確かめている（`deno task check:self`）。

調べるのは仕様で、実装ではない。コードを書く前に、仕様の文章と並べて使う。

## いつも守ること

題材は注文ボタン。ボタンを押すと、画面がサーバーに要求を送る。応答がなければ、
画面は同じ要求を再送する。サーバーは処理の途中で落ちることがある。それでも、次の
2 つはいつも守りたい。

```ts pretest
const rules = {
  "注文は1件まで": (s: State) => s.orders <= 1,
  "完了と表示したら注文がある": (s: State) =>
    s.screen !== "完了" || s.orders >= 1,
};
```

## 設計を比べる

要求には注文ごとの番号を付け、再送でも同じ番号を使う。サーバーは処理した番号を
記録し、記録ずみの番号なら注文を作らずに答える。では、いつ記録すればよいか。

`design([書き込み, …])` は、1 つの要求に対するサーバーの書き込みを、順に並べた
設計。`check(設計, 守ること)` は、起こりうる順番をすべて試した結果を返す。

- 破れたとき: `{ broken: 破れた決まり, steps: そこに至る最短の手順 }`
- 破れなかったとき: `{ states: 調べた状態の数 }`

### 番号を記録しない

まず、番号を使わない場合。応答が遅れただけでも、再送で 2 件目の注文ができる。

```test
check(design(["注文を作る"]), rules): { broken: "注文は1件まで", steps: ["要求を送る", "注文を作る", "再送する", "注文を作る"] }
```

### 注文を作ってから、番号を記録する

間で落ちると、番号が残らない。

```test
check(design(["注文を作る", "番号を記録する"]), rules): { broken: "注文は1件まで", steps: ["要求を送る", "注文を作る", "サーバーが落ちる", "再送する", "注文を作る"] }
```

### 番号を記録してから、注文を作る

順番を逆にすると、今度は注文がないのに完了と表示する。

```test
check(design(["番号を記録する", "注文を作る"]), rules): { broken: "完了と表示したら注文がある", steps: ["要求を送る", "番号を記録する", "サーバーが落ちる", "再送する", "記録ずみと答える", "完了と表示する"] }
```

### 注文と番号を一度に書く

行ける状態は 16 個あり、どこでも決まりは破れない。仕様には「注文と番号を 1 つの
トランザクションで書く」と書く。

```test
check(design(["注文と番号を一度に書く"]), rules): { states: 16 }
```

## モデルが動くことを確かめる

何も起こらないモデルは、どの決まりも破らない。起きてほしいことを「起きない」と
いう決まりにして渡すと、それが起きるまでの手順が返る。

```test
check(design(["注文と番号を一度に書く"]), { "完了しない": (s) => s.screen !== "完了" }): { broken: "完了しない", steps: ["要求を送る", "注文と番号を一度に書く", "完了と表示する"] }
```

## 分からないこと

- **モデルに書いていないこと。** 調べるのは、書いた手順と、限った回数の範囲だけ。
  ここでは再送を 2 回までにしている。
- **「いつかは完了する」こと。** 上の例から分かるのは、完了できる順番があることだけ。
- **実装がモデルのとおりに動くこと。** 見つかった手順は、実装のテストの筋書きに
  使える。

状態の数は、サーバーの台数や注文の数を増やすとすぐに膨らむ。大きな仕様や
「いつかは」を調べるなら、TLA+ や
[Quint](https://github.com/informalsystems/quint) のような専用の道具を使う。

## モデルの作り方

状態は、仕様が区別することだけを持つ。

```ts pretest
interface State {
  screen: "注文前" | "応答待ち" | "完了";
  resends: number; // 残りの再送の回数
  requests: number; // サーバーが受け取っていない要求の数
  written: number; // 処理中の要求で、終わった書き込みの数
  recorded: boolean; // 番号を記録したか
  orders: number; // 注文の数
  replied: boolean; // サーバーが応答したか
}

const writes = {
  "注文を作る": (s: State) => ({ ...s, orders: s.orders + 1 }),
  "番号を記録する": (s: State) => ({ ...s, recorded: true }),
  "注文と番号を一度に書く": (s: State) => ({
    ...s,
    orders: s.orders + 1,
    recorded: true,
  }),
};
```

`next` は、ある状態で起こりうる手順をすべて、名前と次の状態で返す。どれが起きるかは
決めない。

```ts pretest
function design(order: (keyof typeof writes)[]): Model<State> {
  return {
    init: {
      screen: "注文前",
      resends: 2,
      requests: 0,
      written: 0,
      recorded: false,
      orders: 0,
      replied: false,
    },
    next(s) {
      const steps: Record<string, State> = {};

      // サーバー
      if (s.written > 0 || (s.requests > 0 && !s.recorded)) {
        const write = order[s.written];
        const last = s.written === order.length - 1;
        steps[write] = {
          ...writes[write](s),
          requests: s.written === 0 ? s.requests - 1 : s.requests,
          written: last ? 0 : s.written + 1,
          replied: s.replied || last,
        };
      } else if (s.requests > 0) {
        steps["記録ずみと答える"] = {
          ...s,
          requests: s.requests - 1,
          replied: true,
        };
      }
      if (s.written > 0) steps["サーバーが落ちる"] = { ...s, written: 0 };

      // 画面
      if (s.screen === "注文前") {
        steps["要求を送る"] = { ...s, screen: "応答待ち", requests: 1 };
      }
      if (s.screen === "応答待ち" && s.replied) {
        steps["完了と表示する"] = { ...s, screen: "完了" };
      }
      if (s.screen === "応答待ち" && s.resends > 0) {
        steps["再送する"] = {
          ...s,
          resends: s.resends - 1,
          requests: s.requests + 1,
        };
      }
      return steps;
    },
  };
}
```

- 要求や応答が届かないことは、手順にしなくてよい。受け取る手順が起きないまま、ほかの
  手順が進む順番に含まれる。
- サーバーは要求を 1 つずつ処理する。並行に処理する仕様なら、`written` を要求ごとに
  持つ。

## 検査器

近い状態から順に調べるので、最初に見つかった手順が最短になる。

```ts pretest
interface Model<S> {
  init: S;
  next(s: S): Record<string, S>;
}

function check<S>(model: Model<S>, rules: Record<string, (s: S) => boolean>) {
  const seen = new Set([JSON.stringify(model.init)]);
  const queue = [{ state: model.init, steps: [] as string[] }];
  // 調べている間に増えた分も、続けて調べる。
  for (const { state, steps } of queue) {
    for (const [name, holds] of Object.entries(rules)) {
      if (!holds(state)) return { broken: name, steps };
    }
    for (const [name, next] of Object.entries(model.next(state))) {
      const key = JSON.stringify(next);
      if (seen.has(key)) continue;
      seen.add(key);
      queue.push({ state: next, steps: [...steps, name] });
    }
  }
  return { states: seen.size };
}
```

- 状態は `JSON.stringify` で見分ける。`Map` や `Set` は中身が消えるので使わない。
- 数が限りなく増える状態があると終わらない。モデルの側で回数を限る。
