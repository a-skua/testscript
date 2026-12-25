# testscript の設計のモデル (MODELS)

testscript 自身の設計のうち、起こる順番が決まっていないところを小さなモデルにして、
起こりうる順番を総当たりで調べる。やり方は [MODEL_CHECKING.md](MODEL_CHECKING.md)
と同じで、下の例はすべて `deno task check:self` で実行して確かめている。

調べるのは設計で、実装ではない。実装がモデルのとおりに動くことは、`mod_test.ts`
と、各宣言の JSDoc の例で確かめる。モデルの手順の名前は、対応する実装の名前で
書く。

各モデルは、今の設計と、ありそうな別の設計を並べる。別の設計で決まりが破れる
ことは、モデルが決まりを調べられていることの確認にもなる。

## 1. 並列実行と後片付け

`runJobs`（`mod.ts`）は、`forEachConcurrently`（`src/run.ts`）で例を `-j`
個ずつ実行し、`finally` で一時ファイルを消す。例は 3 個、同時に 2 個までとし、
どの例も失敗しうる。いつも守りたいのは次の 3 つ。

```ts pretest
const jobRules = {
  "同時に動く例は2個まで": (s: Jobs) => s.running <= 2,
  "失敗の後は例を始めない": (s: Jobs) => !s.startedAfterFailure,
  "消した後に動いている例はない": (s: Jobs) => !s.removed || s.running === 0,
  "最後には消してある": (s: Jobs, end: boolean) => !end || s.removed,
};
```

今の設計では、失敗の後は新しく始めず、動いている例が終わってから reject する。
行ける状態は 22 個で、どこでも決まりは破れない。

```test
check(jobs({ waitForRunning: true }), jobRules): { states: 22 }
```

`Promise.all` のように最初の失敗ですぐ reject すると、動いている例のファイルを
消してしまう。

```test
check(jobs({ waitForRunning: false }), jobRules): { broken: "消した後に動いている例はない", steps: ["例を始める", "例を始める", "例が失敗する", "結果を返す", "一時ファイルを消す"] }
```

```ts pretest
interface Jobs {
  waiting: number; // まだ始めていない例
  running: number; // 動いている例
  failed: boolean; // どれかが失敗したか
  settled: boolean; // forEachConcurrently が結果を返したか
  removed: boolean; // 一時ファイルを消したか
  startedAfterFailure: boolean;
}

function jobs(design: { waitForRunning: boolean }): Model<Jobs> {
  return {
    init: {
      waiting: 3,
      running: 0,
      failed: false,
      settled: false,
      removed: false,
      startedAfterFailure: false,
    },
    next(s) {
      const steps: Record<string, Jobs> = {};
      if (!s.settled && !s.failed && s.waiting > 0 && s.running < 2) {
        steps["例を始める"] = {
          ...s,
          waiting: s.waiting - 1,
          running: s.running + 1,
          startedAfterFailure: s.startedAfterFailure || s.failed,
        };
      }
      if (s.running > 0) {
        steps["例が通る"] = { ...s, running: s.running - 1 };
        steps["例が失敗する"] = { ...s, running: s.running - 1, failed: true };
      }
      const done = s.waiting === 0 || s.failed;
      const idle = s.running === 0 || (s.failed && !design.waitForRunning);
      if (!s.settled && done && idle) steps["結果を返す"] = { ...s, settled: true };
      if (s.settled && !s.removed) {
        steps["一時ファイルを消す"] = { ...s, removed: true };
      }
      return steps;
    },
  };
}
```

## 2. 結果を 1 回だけ返す

`exec`（`src/run.ts`）は、プロセスの `close`、起動できなかったときの `error`、
制限時間、その 500 ms 後の打ち切りのどれでも結果を返す。どの順番で起きても、
結果は 1 回だけ返し、終わったときには返している。

```ts pretest
const execRules = {
  "結果は1回だけ返す": (s: Exec) => s.settled <= 1,
  "最後には返している": (s: Exec, end: boolean) => !end || s.settled === 1,
};
```

今の設計は、返したことを覚えておき、2 回目からは何もしない。

```test
check(exec({ remember: true }), execRules): { states: 12 }
```

覚えておかないと、起動できなかったときに `error` と `close` の両方で返す。

```test
check(exec({ remember: false }), execRules): { broken: "結果は1回だけ返す", steps: ["error", "close"] }
```

```ts pretest
interface Exec {
  started: boolean | undefined; // 起動できたか。まだ分からなければ undefined
  closed: boolean; // close が届いたか
  timedOut: boolean; // 制限時間になったか
  cutOff: boolean; // 打ち切ったか
  settled: number; // 結果を返した回数
}

function exec(design: { remember: boolean }): Model<Exec> {
  const settle = (s: Exec) =>
    design.remember && s.settled > 0 ? s : { ...s, settled: s.settled + 1 };
  return {
    init: {
      started: undefined,
      closed: false,
      timedOut: false,
      cutOff: false,
      settled: 0,
    },
    next(s) {
      const steps: Record<string, Exec> = {};
      if (s.started === undefined) {
        steps["起動する"] = { ...s, started: true };
        steps["error"] = settle({ ...s, started: false });
      }
      // 起動できなかったときも、error の後に close が届く。
      if (s.started !== undefined && !s.closed) {
        steps["close"] = settle({ ...s, closed: true });
      }
      if (s.started !== false && !s.timedOut && !s.closed) {
        // 制限時間の後は、止めたプロセスの close を待つ。
        steps["制限時間になる"] = { ...s, timedOut: true };
      }
      if (s.timedOut && !s.cutOff && s.started) {
        steps["打ち切る"] = settle({ ...s, cutOff: true });
      }
      return steps;
    },
  };
}
```

- `error` は、起動できなかったときにだけ届くとしている。その後にも `close`
  は届く。起動した後の `error`（シグナルを送れなかったなど）は、`close`
  の前に届けば同じことになる。
- 制限時間のタイマーは、`close` か `error` で止める。モデルでは、`close`
  の後に「制限時間になる」が起きない。

## 3. サーバーを止める

`server` オプション（`src/server.ts`）。例はサーバーが準備できてから 1 個ずつ
始め、その前にサーバーが動いているかを確かめる（`assertRunning`）。サーバーは
いつ落ちてもよく、Ctrl+C もいつ届いてもよい。シグナルを受けたら、サーバーの
プロセスグループを止めてから、同じシグナルを自分に送り直す。

```ts pretest
const serverRules = {
  "サーバーが動いていないときに例を始めない": (s: Run) => !s.startedWithoutServer,
  "終わったらサーバーのグループは止まっている": (s: Run, end: boolean) =>
    !end || s.group === "止めた",
};
```

今の設計では、行ける状態は 48 個で、どこでも決まりは破れない。

```test
check(serverRun({ assertRunning: true, stopBeforeSignal: true }), serverRules): { states: 48 }
```

シグナルをすぐ送り直すと、サーバーが残る。準備を待っている間でも同じ。

```test
check(serverRun({ assertRunning: true, stopBeforeSignal: false }), serverRules): { broken: "終わったらサーバーのグループは止まっている", steps: ["Ctrl+C", "シグナルを送り直す"] }
```

確かめないと、落ちたサーバーに対して例を始める。

```test
check(serverRun({ assertRunning: false, stopBeforeSignal: true }), serverRules): { broken: "サーバーが動いていないときに例を始めない", steps: ["サーバーが落ちる", "例を始める"] }
```

```ts pretest
interface Run {
  server: "起動中" | "動いている" | "落ちた";
  group: "ある" | "止めた"; // サーバーが始めたプロセスも含むグループ
  examples: number; // まだ始めていない例
  running: boolean; // 動いている例があるか
  interrupted: boolean; // シグナルを受けたか
  exited: boolean; // testscript のプロセスが終わったか
  startedWithoutServer: boolean;
}

function serverRun(
  design: { assertRunning: boolean; stopBeforeSignal: boolean },
): Model<Run> {
  return {
    init: {
      server: "起動中",
      group: "ある",
      examples: 2,
      running: false,
      interrupted: false,
      exited: false,
      startedWithoutServer: false,
    },
    next(s) {
      const steps: Record<string, Run> = {};
      if (s.exited) return steps;

      // サーバー
      if (s.server === "起動中") {
        steps["サーバーが準備できる"] = { ...s, server: "動いている" };
      }
      if (s.server !== "落ちた" && s.group === "ある") {
        steps["サーバーが落ちる"] = { ...s, server: "落ちた" };
      }

      // 例を実行する（runJobs）
      const up = s.server === "動いている" && !s.interrupted;
      if (
        s.server !== "起動中" && s.examples > 0 && !s.running &&
        s.group === "ある" && (up || !design.assertRunning)
      ) {
        steps["例を始める"] = {
          ...s,
          examples: s.examples - 1,
          running: true,
          startedWithoutServer: s.startedWithoutServer || !up,
        };
      }
      if (s.running) steps["例が終わる"] = { ...s, running: false };
      // 例がなくなったか、サーバーが動いていなければ、finally で止めて終わる。
      // 準備を待つ間は、シグナルを受けたときだけ（落ちたら「落ちた」になる）。
      const waiting = s.server === "起動中";
      if (!s.running && (waiting ? s.interrupted : s.examples === 0 || !up)) {
        steps["止めて終わる"] = { ...s, group: "止めた", exited: true };
      }

      // シグナル（#onSignal）
      if (!s.interrupted) steps["Ctrl+C"] = { ...s, interrupted: true };
      if (s.interrupted && s.group === "ある") {
        steps["サーバーを止める"] = { ...s, group: "止めた" };
      }
      if (s.interrupted && (s.group === "止めた" || !design.stopBeforeSignal)) {
        steps["シグナルを送り直す"] = { ...s, exited: true };
      }
      return steps;
    },
  };
}
```

- 例は 2 個、同時に 1 個にしている。並列の部分は 1. で調べた。
- サーバーが落ちても、グループにはサーバーが始めたプロセスが残りうる。だから
  「落ちた」は「止めた」に含めない。

## 検査器

[MODEL_CHECKING.md](MODEL_CHECKING.md) のものに、終わりの状態（次の手順がない状態）
を決まりに渡すことを足した。「最後には〜している」という決まりに使う。

```ts pretest
interface Model<S> {
  init: S;
  next(s: S): Record<string, S>;
}

function check<S>(
  model: Model<S>,
  rules: Record<string, (s: S, end: boolean) => boolean>,
) {
  const seen = new Set([JSON.stringify(model.init)]);
  const queue = [{ state: model.init, steps: [] as string[] }];
  for (const { state, steps } of queue) {
    const next = Object.entries(model.next(state));
    for (const [name, holds] of Object.entries(rules)) {
      if (!holds(state, next.length === 0)) return { broken: name, steps };
    }
    for (const [name, s] of next) {
      const key = JSON.stringify(s);
      if (seen.has(key)) continue;
      seen.add(key);
      queue.push({ state: s, steps: [...steps, name] });
    }
  }
  return { states: seen.size };
}
```
