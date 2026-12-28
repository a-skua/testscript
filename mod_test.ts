import {
  assert,
  assertEquals,
  assertGreaterOrEqual,
  assertLess,
  assertMatch,
  assertNotMatch,
  assertRejects,
  assertStringIncludes,
  assertThrows,
} from "@std/assert";
import { parseArgs } from "./cli.ts";
import { parseTypeErrors } from "./src/run.ts";
import { resolvePath, type Runtime, testscript } from "./mod.ts";
import { version as testscriptVersion } from "./lib/version.ts";

/** Whether `cmd --version` runs, and its output. */
async function version(cmd: string): Promise<string | undefined> {
  try {
    const out = await new Deno.Command(cmd, { args: ["--version"] }).output();
    return out.success ? new TextDecoder().decode(out.stdout) : undefined;
  } catch {
    return undefined;
  }
}

const hasNode = (await version("node")) !== undefined;
/** A tsc 5+ for the Node.js tests: $TESTSCRIPT_TSC, or tsc on the PATH. */
const tsc = await (async () => {
  const cmd = Deno.env.get("TESTSCRIPT_TSC") ?? "tsc";
  const v = (await version(cmd))?.match(/(\d+)\.\d+\.\d+/);
  return v && Number(v[1]) >= 5 ? cmd : undefined;
})();
if (hasNode && !tsc) {
  console.warn(
    "Node.js tests run without type checking: set TESTSCRIPT_TSC to a tsc 5+",
  );
}
const runtimes: Runtime[] = hasNode ? ["deno", "node"] : ["deno"];
/** Options that make `runtime` usable in this environment. */
const runtimeOptions = (runtime: Runtime) =>
  runtime === "node" ? { runtime, tsc, check: tsc !== undefined } : {
    runtime,
  };

Deno.test("parseArgs", () => {
  const args = parseArgs(["src", "-o", "out.html", "-q", "--", "--allow-read"]);
  assertEquals(args.paths, ["src"]);
  assertEquals(args.output, "out.html");
  assertEquals(parseArgs(["-f", "json"]).format, "json");
  assertEquals(parseArgs([]).output, undefined);
  assertEquals(args.quiet, true);
  assertEquals(args.runtimeFlags, ["--allow-read"]);
  const node = parseArgs(["-r", "node", "--no-check", "--tsc", "x/tsc"]);
  assertEquals([node.runtime, node.check, node.tsc], ["node", false, "x/tsc"]);
  for (const jobs of ["0", "0.5", "1.5", "x"]) {
    assertThrows(() => parseArgs(["-j", jobs]), Error, "-j needs a positive");
  }
  assertThrows(
    () => parseArgs(["--runtime", "bun"]),
    Error,
    "--runtime must be deno or node",
  );
});

Deno.test("parseTypeErrors gives each type error to its program", () => {
  const a = "/w/.testscript-1-job1.ts", b = "/w/.testscript-1-job2.ts";
  const c = "/w/.testscript-1-job3.ts";
  // As `deno check` prints them: the source line is not indented.
  const deno = [
    "TS2322 [ERROR]: Type 'number' is not assignable to type 'string'.",
    "const s: string = one();",
    "      ~",
    `    at file://${a}:2:7`,
    "",
    "TS2345 [ERROR]: Argument of type 'string' is not assignable.",
    '  { run: () => f("1") },',
    "                 ~~~",
    `    at file://${b}:5:18`,
    "",
    "TS2322 [ERROR]: Type 'string' is not assignable to type 'number'.",
    'const t: number = "x";',
    "      ~",
    `    at file://${a}:3:7`,
    "",
    "Found 3 errors.",
    "",
    "error: Type checking failed.",
    "",
  ].join("\n");
  const got = parseTypeErrors("deno", deno, [a, b, c])!;
  assertEquals([...got.keys()], [a, b, c]);
  assertStringIncludes(got.get(a)!, "const s: string = one();");
  assertStringIncludes(got.get(a)!, `${a}:3:7`);
  assertMatch(got.get(b)!, /^TS2345 .*\n.*\n.*\n.*:5:18$/);
  assertEquals(got.get(c), "");

  const tsc = [
    ".testscript-1-job1.mts(2,7): error TS2322: Type 'number' is not assignable to type 'string'.",
    "  Some elaboration.",
    "sub/.testscript-1-job3.mts(1,1): error TS2304: Cannot find name 'x'.",
    "",
  ].join("\n");
  const m = [a, b, c].map((f) => f.replace(/\.ts$/, ".mts"));
  const nodeGot = parseTypeErrors("node", tsc, m)!;
  assertEquals(nodeGot.get(m[0]), tsc.split("\n").slice(0, 2).join("\n"));
  assertEquals(nodeGot.get(m[1]), "");
  assertStringIncludes(nodeGot.get(m[2])!, "TS2304");
});

Deno.test("parseTypeErrors gives up on output it cannot attribute", () => {
  const a = "/w/.testscript-1-job1.ts";
  for (
    const [runtime, out] of [
      // An error in the documented file, not in a program.
      ["deno", "TS2322 [ERROR]: x\nconst a = 1;\n    at file:///w/m.ts:1:7\n"],
      // Not a type error.
      ["deno", "error: unexpected argument '--inspect' found\n"],
      ["deno", 'error: Module not found "file:///w/x.ts".\n'],
      ["node", "m.ts(1,7): error TS2322: x\n"],
      ["node", "error TS5083: Cannot read file '/w/tsconfig.json'.\n"],
      // Failed without saying why.
      ["deno", ""],
    ] as const
  ) {
    assertEquals(parseTypeErrors(runtime, out, [a]), undefined, out);
  }
});

for (const runtime of runtimes) {
  Deno.test(`the passing examples pass (${runtime})`, async () => {
    const report = await testscript({
      paths: ["./example/math.ts", "./example/math.md"].map((p) =>
        new URL(p, import.meta.url).pathname
      ),
      output: "",
      ...runtimeOptions(runtime),
    });
    assertEquals(report.failures, []);
    assertEquals(report.summary.failed, 0);
    assertGreaterOrEqual(report.summary.passed, 10, "too few examples ran");
    assertStringIncludes(report.content, "example/math.ts");
  });

  Deno.test({
    name: `example/failing.ts fails as documented (${runtime})`,
    // Some of its failures are type errors.
    ignore: runtime === "node" && !tsc,
    async fn() {
      const report = await testscript({
        paths: [new URL("./example/failing.ts", import.meta.url).pathname],
        cwd: new URL(".", import.meta.url).pathname,
        output: "",
        ...runtimeOptions(runtime),
      });
      const s = report.summary;
      assertEquals(
        [s.passed, s.failed, s.casesPassed, s.casesFailed],
        [6, 10, 7, 6],
      );
      assertEquals(
        report.failures.map((f) => [f.line, f.symbol]),
        [
          [17, "double"],
          [35, "parsePositive"],
          [40, "parsePositive"],
          [45, "parsePositive"],
          [51, "parsePositive"],
          [67, "userName"],
          [74, "userName"],
          [90, "yen"],
          [97, "yen"],
          [104, "yen"],
        ],
      );
      assertEquals(report.failures[0].message, "double(3): expected 6, got 7");
      assertStringIncludes(
        report.failures[4].message,
        "a test block has no comments: write `@example <comment>` (in Markdown, a heading) above a test block of its own",
      );
    },
  });

  Deno.test(`failures are reported (${runtime})`, async () => {
    const dir = await Deno.makeTempDir();
    try {
      await Deno.writeTextFile(
        `${dir}/m.ts`,
        [
          "/**",
          " * ```test",
          " * (1): 2",
          " * (2): 3",
          " * ```",
          " *",
          " * ```ts",
          ' * throw new Error("boom");',
          " * ```",
          " */",
          "export function inc(n: number): number { return n === 2 ? 0 : n + 1; }",
        ].join("\n"),
      );
      const stderr: string[] = [];
      const report = await testscript({
        paths: [dir],
        cwd: dir,
        output: "",
        ...runtimeOptions(runtime),
        onResult: (_, r) => stderr.push(r.stderr),
      });
      assertEquals(report.summary.failed, 2);
      assertEquals(report.summary.casesPassed, 1);
      assertEquals(
        report.failures.map((f) => [f.file, f.line, f.symbol]),
        [["m.ts", 3, "inc"], ["m.ts", 8, "inc"]],
      );
      assertEquals(report.failures[0].message, "inc(2): expected 3, got 0");
      assertStringIncludes(report.failures[1].message, "Error: boom");
      // The stack trace points at the documentation.
      const trace = stderr.join("\n");
      assertStringIncludes(trace, "m.ts:8:");
      assertNotMatch(trace, /\.testscript-/);
      // The temporary programs are removed.
      const names = [];
      for await (const e of Deno.readDir(dir)) names.push(e.name);
      assertEquals(names, ["m.ts"]);
    } finally {
      await Deno.remove(dir, { recursive: true });
    }
  });

  Deno.test({
    name: `type errors are reported (${runtime})`,
    ignore: runtime === "node" && !tsc,
    async fn() {
      const dir = await Deno.makeTempDir();
      try {
        await Deno.writeTextFile(
          `${dir}/m.ts`,
          [
            "/**",
            " * ```ts",
            " * const s: string = one();",
            " * ```",
            " */",
            "export function one(): number { return 1; }",
          ].join("\n"),
        );
        const stderr: string[] = [];
        const report = await testscript({
          paths: [dir],
          cwd: dir,
          output: "",
          ...runtimeOptions(runtime),
          onResult: (_, r) => stderr.push(r.stderr),
        });
        assertEquals(report.summary.failed, 1);
        const out = stderr.join("\n");
        assertMatch(out, /TS2322/);
        assertStringIncludes(out, "m.ts:3:");
        const names = [];
        for await (const e of Deno.readDir(dir)) names.push(e.name);
        assertEquals(names, ["m.ts"]);
      } finally {
        await Deno.remove(dir, { recursive: true });
      }
    },
  });
}

Deno.test("the report keeps the version of testscript with a title of one's own", async () => {
  const root = new URL(".", import.meta.url).pathname;
  for (const format of ["json", "html"] as const) {
    const report = await testscript({
      paths: ["example/math.ts"],
      cwd: root,
      output: "",
      format,
      title: "My docs",
    });
    if (format === "json") {
      const { meta } = JSON.parse(report.content);
      assertEquals([meta.title, meta.testscriptVersion], [
        "My docs",
        testscriptVersion,
      ]);
    } else {
      assertStringIncludes(report.content, "<title>My docs</title>");
      assertStringIncludes(report.content, `testscript ${testscriptVersion}`);
    }
  }
});

Deno.test("the JSON report has the results of every file", async () => {
  const dir = await Deno.makeTempDir();
  try {
    const root = new URL(".", import.meta.url).pathname;
    const report = await testscript({
      paths: ["example/math.ts", "example/failing.ts"],
      cwd: root,
      output: `${dir}/out.json`,
    });
    assertEquals(report.format, "json");
    const json = JSON.parse(await Deno.readTextFile(`${dir}/out.json`));
    assertEquals(json, JSON.parse(report.content));
    assertEquals(json.version, 2);
    assertEquals(json.status, "fail");
    assertEquals(json.summary, report.summary);
    assertEquals(
      json.files.map((
        f: { path: string; status: string },
      ) => [f.path, f.status]),
      [["example/math.ts", "pass"], ["example/failing.ts", "fail"]],
    );
    const double = json.files[1].blocks[0];
    assertEquals([double.symbol, double.lang, double.line, double.status], [
      "double",
      "test",
      17,
      "fail",
    ]);
    assertEquals(double.cases[1], {
      line: 18,
      call: "double(3)",
      expected: "6",
      actual: "7",
      status: "fail",
    });
    // An explicit format wins over the extension.
    const html = await testscript({
      paths: ["example/math.ts"],
      cwd: root,
      output: "",
      format: "html",
    });
    assertStringIncludes(html.content, "<!DOCTYPE html>");
  } finally {
    await Deno.remove(dir, { recursive: true });
  }
});

Deno.test({
  name: "the CLI runs under Node.js",
  ignore: !hasNode,
  async fn() {
    const args = ["cli.ts", "-q", "-o", "", "example/math.ts"];
    if (tsc) args.splice(1, 0, "--tsc", tsc);
    else args.splice(1, 0, "--no-check");
    const out = await new Deno.Command("node", {
      args,
      cwd: new URL(".", import.meta.url).pathname,
    }).output();
    const stdout = new TextDecoder().decode(out.stdout);
    const stderr = new TextDecoder().decode(out.stderr);
    assert(out.success, `exit ${out.code}: ${stdout}${stderr}`);
    assertStringIncludes(stdout, "ok | ");
    assertStringIncludes(stdout, "| 0 failed");
  },
});

for (const runtime of runtimes) {
  Deno.test(`the CLI reads a diff from stdin (${runtime})`, async () => {
    const dir = await Deno.makeTempDir();
    try {
      const cli = runtime === "deno"
        ? ["deno", "run", "-A", "cli.ts"]
        : ["node", "--disable-warning=ExperimentalWarning", "cli.ts"];
      const child = new Deno.Command(cli[0], {
        args: [
          ...cli.slice(1),
          "-q",
          "--no-check",
          "--diff",
          "-",
          "-o",
          `${dir}/out.json`,
          "example/failing.ts",
        ],
        cwd: new URL(".", import.meta.url).pathname,
        stdin: "piped",
        stdout: "piped",
        stderr: "piped",
      }).spawn();
      const writer = child.stdin.getWriter();
      // Changes the second case of double, on line 18.
      await writer.write(
        new TextEncoder().encode(
          "--- a/example/failing.ts\n+++ b/example/failing.ts\n@@ -18 +18 @@\n- * (3): 5\n+ * (3): 6\n",
        ),
      );
      await writer.close();
      const out = await child.output();
      assertEquals(out.code, 1, new TextDecoder().decode(out.stderr));
      const json = JSON.parse(await Deno.readTextFile(`${dir}/out.json`));
      const file = json.files[0];
      const double = file.blocks[0];
      assertEquals(
        [file.changed, double.changed, double.cases[0].changed],
        [true, true, undefined],
      );
      assertEquals(double.cases[1].line, 18);
      assertEquals(double.cases[1].changed, true);
      assertEquals(file.blocks[1].changed, undefined);
    } finally {
      await Deno.remove(dir, { recursive: true });
    }
  });
}

for (const runtime of runtimes) {
  Deno.test(`the CLI fails under --min-coverage (${runtime})`, async () => {
    const code = [
      "/**",
      " * ```test",
      " * (4): 2",
      " * ```",
      " */",
      "export function half(n: number): number {",
      "  return n / 2;",
      "}",
      "",
      "/** Never called. */",
      "export function twice(n: number): number {",
      "  return n * 2;",
      "}",
      "",
    ].join("\n");
    await withFiles({ "half.ts": code }, async (cwd) => {
      const root = new URL(".", import.meta.url).pathname;
      const cli = runtime === "deno"
        ? ["deno", "run", "-A", `${root}cli.ts`]
        : ["node", "--disable-warning=ExperimentalWarning", `${root}cli.ts`];
      const run = async (min: string) => {
        const out = await new Deno.Command(cli[0], {
          args: [
            ...cli.slice(1),
            "-q",
            "--no-check",
            "--min-coverage",
            min,
            "-o",
            "out.json",
            "half.ts",
          ],
          cwd,
        }).output();
        const stdout = new TextDecoder().decode(out.stdout);
        const json = JSON.parse(await Deno.readTextFile(`${cwd}/out.json`));
        return { code: out.code, stdout, coverage: json.coverage };
      };
      const short = await run("100");
      assertEquals(short.code, 1, short.stdout);
      assertStringIncludes(
        short.stdout,
        "coverage is under --min-coverage 100%",
      );
      assertStringIncludes(short.stdout, "FAILED | 1 passed | 0 failed");
      const { lines, covered } = short.coverage;
      assert(0 < covered && covered < lines, `${covered} of ${lines} lines`);
      // Exactly the share that ran is enough, a little more is not.
      const share = covered * 100 / lines;
      const enough = await run(String(share));
      assertEquals(enough.code, 0, enough.stdout);
      assertStringIncludes(enough.stdout, "ok | 1 passed | 0 failed");
      assertNotMatch(enough.stdout, /under --min-coverage/);
      assertEquals((await run(String(share + 0.01))).code, 1);
    });
  });
}

/** Runs `fn` in a temporary directory with the given files. */
async function withFiles(
  files: Record<string, string>,
  fn: (dir: string) => Promise<void>,
) {
  const dir = await Deno.realPath(await Deno.makeTempDir());
  try {
    for (const [name, text] of Object.entries(files)) {
      const slash = name.lastIndexOf("/");
      if (slash > 0) {
        await Deno.mkdir(`${dir}/${name.slice(0, slash)}`, { recursive: true });
      }
      await Deno.writeTextFile(`${dir}/${name}`, text);
    }
    await fn(dir);
  } finally {
    await Deno.remove(dir, { recursive: true });
  }
}

/** A documented declaration with one code block. */
const documented = (lang: string, code: string, declaration: string) =>
  `/**\n * \`\`\`${lang}\n${
    code.split("\n").map((l) => ` * ${l}\n`).join("")
  } * \`\`\`\n */\n${declaration}\n`;

const ID = "export function id(x: unknown): unknown { return x; }";

for (const runtime of runtimes) {
  const options = { output: "", ...runtimeOptions(runtime) };

  Deno.test(`values are compared by content (${runtime})`, async () => {
    const equal = [
      '(new Map([[{ id: 1 }, "x"]])): new Map([[{ id: 1 }, "x"]])',
      "(new Set([{ a: 1 }, { a: 2 }, 3])): new Set([3, { a: 2 }, { a: 1 }])",
      "(new Set([[1], [1]])): new Set([[1], [1]])",
      "(Uint8Array.of(1, 2).buffer): Uint8Array.of(1, 2).buffer",
      "(new DataView(Uint8Array.of(9, 1).buffer, 1)): new DataView(Uint8Array.of(1).buffer)",
      "(Uint8Array.of(1)): Uint8Array.of(1)",
      '(new URL("http://a/")): new URL("http://a/")',
    ];
    const different = [
      '(new Map([[{ id: 1 }, "x"]])): new Map([[{ id: 1 }, "y"]])',
      '(new Map([[{ id: 1 }, "x"]])): new Map([[{ id: 2 }, "x"]])',
      "(new Set([[1], [1]])): new Set([[1], [2]])",
      "(new Set([1])): new Set([{}])",
      "(Uint8Array.of(1).buffer): Uint8Array.of(2).buffer",
      "(Uint8Array.of(1).buffer): Uint8Array.of(1, 0).buffer",
      "(new DataView(Uint8Array.of(1).buffer)): new DataView(Uint8Array.of(2).buffer)",
      "(Uint8Array.of(1)): Uint8Array.of(2)",
      '(new URL("http://a/")): new URL("http://b/")',
      "(Object(1)): Object(2)",
    ];
    await withFiles({
      "equal.ts": documented("test", equal.join("\n"), ID),
      "different.ts": documented("test", different.join("\n"), ID),
    }, async (cwd) => {
      const run = (path: string) =>
        // URL needs types that a project without @types/node does not have.
        testscript({ ...options, cwd, paths: [path], check: false });
      assertEquals((await run("equal.ts")).failures, []);
      const { summary } = await run("different.ts");
      assertEquals([summary.casesPassed, summary.casesFailed], [0, 10]);
    });
  });

  Deno.test(`coverage counts the lines that ran (${runtime})`, async () => {
    const half = [
      "/**",
      " * ```test",
      " * (4): 2",
      " * ```",
      " */",
      "export function half(n: number): number {",
      "  if (n % 2 !== 0) {",
      '    throw new Error("odd");',
      "  }",
      "  return n / 2;",
      "}",
      "",
      "/** Never called. */",
      "export function twice(n: number): number {",
      "  return n * 2;",
      "}",
      "",
      "/** Only types. */",
      "export interface Shape {",
      "  sides: number;",
      "}",
      "",
    ].join("\n");
    await withFiles({
      "half.ts": half,
      "unused.ts": documented("ts ignore", "unused();", ID),
    }, async (cwd) => {
      const report = await testscript({
        ...options,
        cwd,
        paths: ["half.ts", "unused.ts"],
        format: "json",
        coverage: true,
      });
      assertEquals(report.failures, []);
      const json = JSON.parse(report.content);
      const [file, unused] = json.files;
      for (const line of [8, 14, 15]) {
        assert(file.coverage.notRun.includes(line), `line ${line} ran`);
      }
      for (const line of [6, 7, 10]) {
        assert(
          !file.coverage.notRun.includes(line),
          `line ${line} did not run`,
        );
      }
      assertEquals(unused.coverage, undefined); // no example loaded it
      assertEquals(json.coverage, {
        lines: file.coverage.lines,
        covered: file.coverage.covered,
      });
      assertEquals(report.coverage, json.coverage);
      assertEquals(
        [...Deno.readDirSync(cwd)].map((e) => e.name).sort(),
        ["half.ts", "unused.ts"],
      );
      const plain = await testscript({ ...options, cwd, paths: ["half.ts"] });
      assertEquals(plain.coverage, undefined);
      // Node.js records the path that a symbolic link leads to.
      await Deno.symlink("half.ts", `${cwd}/link.ts`);
      const linked = await testscript({
        ...options,
        cwd,
        paths: ["link.ts"],
        coverage: true,
      });
      assertEquals(linked.coverage, json.coverage);
    });
  });

  Deno.test(`objects with their own toString are compared by it (${runtime})`, async () => {
    const pretest =
      "class P { #v: number; constructor(v: number) { this.#v = v; } toString() { return `P(${this.#v})`; } }";
    const cases = [
      // Equal: the same string.
      "(new P(1)): new P(1)",
      '({ a: 1, toString: () => "x" }): { a: 2, toString: () => "x" }',
      "([new P(1)]): [new P(1)]",
      // Different: private fields that structure alone does not see.
      "(new P(1)): new P(2)",
      "([new P(1)]): [new P(2)]",
      // A built-in toString does not count.
      "([1, 2]): [1, 2, 3]",
      "(new Date(0)): new Date(1)",
      // Node.js writes Buffer's toString in JavaScript, but it is built in.
      "(Buffer.from([0xff])): Buffer.from([0xfe])",
      // Either side may have its own toString.
      '(new Date(0)): Object.assign(new Date(0), { toString: () => "x" })',
      '(Object.assign(new Date(0), { toString: () => "x" })): new Date(0)',
      // Equal again.
      "(Buffer.from([0xff])): Buffer.from([0xff])",
    ];
    await withFiles({
      "m.ts": `/**\n * \`\`\`ts pretest\n * ${pretest}\n * \`\`\`\n *\n` +
        documented("test", cases.join("\n"), ID).slice("/**\n".length),
    }, async (cwd) => {
      // Buffer needs types that a project without @types/node does not have.
      const report = await testscript({
        ...options,
        cwd,
        format: "json",
        check: false,
      });
      const got = JSON.parse(report.content).files[0].blocks
        .find((b: { lang: string }) => b.lang === "test").cases
        .map((c: { status: string; actual: string }) => [c.status, c.actual]);
      assertEquals(got, [
        ["pass", "P(1)"],
        ["pass", "x"],
        ["pass", got[2][1]], // inside an array, shown as the runtime shows it
        ["fail", "P(1)"],
        ["fail", got[4][1]],
        ["fail", got[5][1]],
        ["fail", got[6][1]],
        ["fail", got[7][1]],
        ["fail", got[8][1]],
        ["fail", "x"],
        ["pass", got[10][1]],
      ]);
    });
  });

  Deno.test(`results follow unfinished output (${runtime})`, async () => {
    await withFiles({
      "m.js": 'import process from "node:process";\n' + documented(
        "test",
        "(): 1",
        'export function f() { process.stdout.write("progress"); return 1; }',
      ),
    }, async (cwd) => {
      const report = await testscript({ ...options, cwd, check: false });
      assertEquals(report.failures, []);
      assertStringIncludes(report.content, "progress");
    });
  });

  Deno.test(`separately exported names can be tested (${runtime})`, async () => {
    await withFiles({
      "m.ts":
        documented("test", "(1): 1", "function f(a: number) { return a; }") +
        documented(
          "test",
          "(1): 2",
          "function g(a: number) { return a + 1; }",
        ) +
        "export { f as renamed };\nexport default g;\n",
      "class.ts": [
        "export default class C {",
        "  /**",
        "   * ```test",
        "   * (1): 1",
        "   * (2): 2",
        "   * ```",
        "   */",
        "  static of(n: number) { return n; }",
        "}",
      ].join("\n"),
    }, async (cwd) => {
      assertEquals((await testscript({ ...options, cwd })).failures, []);
    });
  });

  Deno.test(`module docs call exports by name (${runtime})`, async () => {
    await withFiles({
      "add.ts": "export const add = (a: number, b: number) => a + b;\n",
      "m.ts": [
        "/**",
        " * ```ts pretest",
        " * const inc = 1;",
        " * ```",
        " * ```test",
        " * inc(inc): 2",
        " * add(1, 2): 3",
        " * Counter.from(2): 2",
        " * Counter.from(-1): throws",
        " * inc(1): 3",
        " * nope(1): 1",
        " * ```",
        " * @module",
        " */",
        'export { add } from "./add.ts";',
        "export async function inc(n: number) { return await n + 1; }",
        "export class Counter {",
        "  static min = 0;",
        "  static from(n: number) {",
        "    if (n < this.min) throw new RangeError();",
        "    return n;",
        "  }",
        "}",
      ].join("\n"),
    }, async (cwd) => {
      const report = await testscript({ ...options, cwd, paths: ["m.ts"] });
      const s = report.summary;
      // Each line of the test block is a test.
      assertEquals(
        [s.passed, s.failed, s.casesPassed, s.casesFailed],
        [4, 2, 4, 2],
      );
      assertEquals(report.failures, [{
        file: "m.ts",
        line: 6,
        symbol: "(module)",
        message: "inc(1): expected 3, got 2",
      }]);
      assertStringIncludes(
        report.content,
        "nope is not a named export of m.ts",
      );
    });
  });

  Deno.test(`Markdown files are documented (${runtime})`, async () => {
    await withFiles({
      "m.ts": "export const inc = (n: number) => n + 1;\n",
      "README.md": [
        "```ts pretest",
        'import { inc } from "./m.ts";',
        "```",
        "```test",
        "inc(1): 2",
        "inc(1): 3",
        "```",
        // Without imports, both must still be modules of their own.
        "```ts",
        "const a = 1;",
        "```",
        "```ts",
        "const a = 2;",
        'throw new Error("boom");',
        "```",
      ].join("\n"),
    }, async (cwd) => {
      const stderr: string[] = [];
      const report = await testscript({
        ...options,
        cwd,
        paths: ["README.md"],
        onResult: (_, r) => stderr.push(r.stderr),
      });
      const s = report.summary;
      assertEquals(
        [s.passed, s.failed, s.casesPassed, s.casesFailed],
        [2, 2, 1, 1],
      );
      assertEquals(
        report.failures.map((f) => [f.file, f.line, f.symbol]),
        [["README.md", 5, "(document)"], ["README.md", 12, "(document)"]],
      );
      assertStringIncludes(stderr.join("\n"), "README.md:13:");
      // A directory is searched for them too.
      const all = await testscript({ ...options, cwd, paths: ["."] });
      assertEquals(all.files, [`${cwd}/README.md`, `${cwd}/m.ts`]);
      assertEquals(all.summary.failed, 2);
    });
  });

  Deno.test(`generated imports may be unused (${runtime})`, async () => {
    const compilerOptions = { strict: true, noUnusedLocals: true };
    await withFiles({
      "deno.json": JSON.stringify({ compilerOptions }),
      "tsconfig.json": JSON.stringify({
        compilerOptions: {
          ...compilerOptions,
          target: "esnext",
          module: "esnext",
          moduleResolution: "bundler",
        },
      }),
      "m.ts":
        documented("ts", "one();", "export function one() { return 1; }") +
        documented("test", "(): 2", "export function two() { return 2; }") +
        "export interface Unused {}\n",
    }, async (cwd) => {
      assertEquals((await testscript({ ...options, cwd })).failures, []);
    });
  });

  Deno.test(`pretest blocks prepare test blocks (${runtime})`, async () => {
    const compilerOptions = { strict: true, noUnusedLocals: true };
    await withFiles({
      "deno.json": JSON.stringify({ compilerOptions }),
      "tsconfig.json": JSON.stringify({
        compilerOptions: {
          ...compilerOptions,
          target: "esnext",
          module: "esnext",
          moduleResolution: "bundler",
        },
      }),
      "box.ts":
        "export class Box { v; constructor(v: unknown) { this.v = v; } }\n" +
        "export const box = (v: unknown) => new Box(v);\n" +
        "export interface Unused<T> { t: T }\n",
      "m.ts": [
        "/**",
        " * ```ts pretest",
        ' * import { box, type Unused } from "./box.ts";',
        " * ```",
        " * @module",
        " */",
        'import { type Box, box } from "./box.ts";',
        "/**",
        " * ```ts pretest",
        " * const two = await Promise.resolve(2);",
        " * // Hides the function from the cases, not from the call.",
        " * const wrap = 3;",
        " * ```",
        " * ```test",
        " * (1): box(1)",
        " * (two): box(2)",
        " * (wrap): box(3)",
        " * ```",
        " */",
        "export function wrap(v: number): Box { return box(v); }",
        documented("test", "(): 1", "export function one() { return 1; }"),
      ].join("\n"),
    }, async (cwd) => {
      const report = await testscript({
        ...options,
        cwd,
        paths: ["m.ts"],
        format: "json",
      });
      assertEquals(report.failures, []);
      const s = report.summary;
      assertEquals([s.passed, s.casesPassed], [4, 4]);
      const { files } = JSON.parse(report.content);
      assertEquals(
        files[0].blocks.map((b: { lang: string }) => b.lang),
        ["test", "test"],
      );
    });
  });

  Deno.test(`exports may have the names of globals (${runtime})`, async () => {
    const names = [
      ...["Map", "Set", "Date", "Promise", "Error", "Object", "Reflect"],
      ...["JSON", "RegExp", "Number", "Uint8Array", "console"],
    ];
    // One case passes and one fails, so that a broken comparison shows.
    const cases = "(1): { a: [1] }\n(1): { a: [2] }";
    const f = "export const f = async (n: number) => ({ a: [n] });";
    await withFiles({
      "Record.ts": documented("test", cases, f) +
        "export interface Record<T extends string, A extends number> { t: T; a: A }\n",
      "pretest.ts": documented("test", cases, f).replace(
        "/**\n",
        "/**\n * ```ts pretest\n * class Map {}\n * type Record = 1;\n * ```\n",
      ),
      ...Object.fromEntries(names.map((n) => [
        `${n}.ts`,
        // Not async, which needs the global Promise.
        documented("test", cases, f.replace("async ", "")) +
        `class Own { own = 1; }\nexport { Own as ${n} };\n`,
      ])),
    }, async (cwd) => {
      const report = await testscript({ ...options, cwd });
      assertEquals(
        report.failures.map((f) => f.message),
        report.files.map(() => "f(1): expected { a: [2] }, got { a: [ 1 ] }"),
      );
      assertEquals(report.summary.casesPassed, report.files.length);
    });
  });

  Deno.test(`stack traces leave out the harness (${runtime})`, async () => {
    await withFiles({
      "m.ts": documented(
        "test",
        "(1): 1\n(2): 2",
        'export function f(n: number): unknown {\n  console.error(new Error("printed"));\n  if (n === 1) throw new Error("thrown");\n  return new Error("returned");\n}',
      ),
    }, async (cwd) => {
      let output = "";
      const report = await testscript({
        ...options,
        cwd,
        format: "json",
        onResult: (_, r) => output += r.stdout + r.stderr,
      });
      assertEquals(report.summary.casesFailed, 2);
      for (const text of [output, report.content]) {
        assertStringIncludes(text, "thrown");
        // The call in the documentation.
        assertStringIncludes(text, "m.ts:3:");
        assertNotMatch(text, /\.testscript-|harness/);
      }
      const names = [...Deno.readDirSync(cwd)].map((e) => e.name);
      assertEquals(names, ["m.ts"]);
    });
  });

  Deno.test(`errors in pretest blocks have their line (${runtime})`, async () => {
    const run = async (code: string) => {
      let stderr = "", failed = 0;
      await withFiles({
        "m.ts": [
          "/**",
          " * ```ts pretest",
          " * const ok = 1;",
          ` * ${code}`,
          " * ```",
          " * ```test",
          " * (ok): 1",
          " * ```",
          " */",
          "export function id(v: number): number { return v; }",
        ].join("\n"),
      }, async (cwd) => {
        const report = await testscript({
          ...options,
          cwd,
          onResult: (_, r) => stderr += r.stderr,
        });
        failed = report.summary.failed;
      });
      assertEquals(failed, 1);
      assertStringIncludes(stderr, "m.ts:4:");
      return stderr;
    };
    assertStringIncludes(await run('throw new Error("boom");'), "boom");
    if (options.check !== false) {
      assertStringIncludes(await run('const n: number = "x";'), "TS2322");
    }
  });

  Deno.test(`paths may contain URL syntax (${runtime})`, async () => {
    await withFiles({
      "d#1/a#b?c%20.ts": documented("test", "(1): 1", ID) +
        documented("js", 'throw new Error("boom");', "export const x = 1;"),
    }, async (dir) => {
      const stderr: string[] = [];
      const report = await testscript({
        ...options,
        cwd: `${dir}/d#1`,
        // tsc does not resolve escaped specifiers.
        check: runtime === "deno",
        onResult: (_, r) => stderr.push(r.stderr),
      });
      assertEquals(report.summary.casesPassed, 1);
      assertEquals(report.summary.failed, 1);
      assertNotMatch(stderr.join(""), /\.testscript-/);
    });
  });

  Deno.test(`concurrent calls do not interfere (${runtime})`, async () => {
    const names = ["a", "b", "c", "d"];
    await withFiles(
      Object.fromEntries(names.map((n) => [
        `${n}.ts`,
        documented("test", `(): "${n}"`, `export const f = () => "${n}";`),
      ])),
      async (cwd) => {
        const reports = await Promise.all(
          names.map((n) => testscript({ ...options, cwd, paths: [`${n}.ts`] })),
        );
        assertEquals(reports.flatMap((r) => r.failures), []);
      },
    );
  });
}

Deno.test("a failure waits for the running examples", async () => {
  await withFiles({
    "m.js": documented("js", "1;", "export const a = 1;") + documented(
      "js",
      "await new Promise((r) => setTimeout(r, 1000));",
      "export const b = 1;",
    ) + documented("js", "2;", "export const c = 1;"),
  }, async (cwd) => {
    let calls = 0;
    const run = testscript({
      cwd,
      output: "",
      concurrency: 2,
      onResult() {
        throw new Error(`call ${++calls}`);
      },
    });
    await assertRejects(() => run, Error, "call 1");
    assertEquals(calls, 2, "the third example must not start");
  });
});

Deno.test("cwd is relative to the current directory", async () => {
  const report = await testscript({
    cwd: "example",
    paths: ["math.ts"],
    output: "",
  });
  assertEquals(report.files, [resolvePath(Deno.cwd(), "example/math.ts")]);
});

Deno.test("concurrency must be a positive integer", async () => {
  for (const concurrency of [0, 0.5, -1, NaN]) {
    await assertRejects(
      () => testscript({ paths: ["example"], output: "", concurrency }),
      Error,
      "concurrency must be a positive integer",
    );
  }
});

/**
 * A server that responds at `/` with `status`, and at `/exit` exits. It
 * prints its pid, and starts a process of its own when `child` is set.
 */
const SERVER = (port: number, { status = 200, child = false } = {}) =>
  [
    'import { spawn } from "node:child_process";',
    'import { createServer } from "node:http";',
    'import { writeFileSync } from "node:fs";',
    child
      ? 'const { pid } = spawn("sleep", ["30"], { stdio: "ignore" });'
      : "const pid = 0;",
    'writeFileSync("pids", `${process.pid} ${pid}`);',
    'console.log("starting");',
    "createServer((req, res) => {",
    '  if (req.url === "/exit") { console.error("bye"); process.exit(3); }',
    `  res.writeHead(${status}).end("hello");`,
    `}).listen(${port}, "127.0.0.1");`,
  ].join("\n");

/** A port that nothing listens on. */
function freePort(): number {
  const listener = Deno.listen({ hostname: "127.0.0.1", port: 0 });
  const { port } = listener.addr;
  listener.close();
  return port;
}

/** Whether a process runs. A zombie does not. */
async function runs(pid: string): Promise<boolean> {
  const ps = await new Deno.Command("ps", {
    args: ["-o", "stat=", "-p", pid],
  }).output();
  return /^[^Z]/.test(new TextDecoder().decode(ps.stdout).trim());
}

/** An example that prints what the server at `url` responds with. */
const fetches = (url: string, name: string) =>
  documented(
    "js",
    `console.log(await (await fetch("${url}")).text());`,
    `export const ${name} = 1;`,
  );

for (const runtime of hasNode ? runtimes : []) {
  const options = {
    output: "",
    ...runtimeOptions(runtime),
    runtimeFlags: runtime === "deno" ? ["--allow-net"] : [],
  };

  Deno.test({
    name: `a server runs during the examples (${runtime})`,
    ignore: Deno.build.os === "windows",
    async fn() {
      const port = freePort();
      const url = `http://127.0.0.1:${port}/`;
      await withFiles({
        "m.js": fetches(url, "a") + fetches(url, "b"),
        "server.mjs": SERVER(port, { status: 404, child: true }),
      }, async (cwd) => {
        const stdout: string[] = [];
        const report = await testscript({
          ...options,
          cwd,
          paths: ["m.js"],
          // The shell starts the server, and does not become it.
          server: { command: "node server.mjs; exit $?", url },
          onResult: (_, r) => stdout.push(r.stdout),
        });
        assertEquals(report.failures, []);
        assertEquals(stdout, ["hello\n", "hello\n"]);
        const pids = (await Deno.readTextFile(`${cwd}/pids`)).split(" ");
        assertEquals(await Promise.all(pids.map(runs)), [false, false]);
      });
    },
  });
}

Deno.test({
  name: "a server that is already running",
  async fn() {
    let status = 200;
    const running = Deno.serve(
      { hostname: "127.0.0.1", port: 0, onListen() {} },
      () => new Response("hello", { status }),
    );
    const url = `http://127.0.0.1:${running.addr.port}/`;
    try {
      await withFiles({ "m.js": fetches(url, "a") }, async (cwd) => {
        const run = (reuseExisting?: boolean) =>
          testscript({
            cwd,
            output: "",
            runtimeFlags: ["--allow-net"],
            server: { command: "echo started > started", url, reuseExisting },
          });
        await assertRejects(() => run(), Error, "already running");
        assertEquals((await run(true)).failures, []);
        assertEquals(await (await fetch(url)).text(), "hello", "stopped");
        status = 503;
        await assertRejects(() => run(true), Error, "responds with 503");
        await assertRejects(() => Deno.stat(`${cwd}/started`));
      });
    } finally {
      await running.shutdown();
    }
  },
});

Deno.test({
  name: "a server that fails, fails the run with its output",
  ignore: !hasNode || Deno.build.os === "windows",
  async fn() {
    const port = freePort();
    const url = `http://127.0.0.1:${port}/`;
    await withFiles({
      "m.js": fetches(url, "a"),
      "exit.js": documented(
        "js",
        `await fetch("${url}exit").catch(() => {});`,
        "export const a = 1;",
      ),
      "types.ts": documented(
        "ts",
        'const n: number = "x";',
        "export const a = 1;",
      ),
      "none.js": "/** No examples. */\nexport const a = 1;\n",
      "server.mjs": SERVER(port),
      "busy.mjs": SERVER(port, { status: 503 }),
    }, async (cwd) => {
      let ran = 0;
      const run = (command: string, path = "m.js", timeoutMs?: number) =>
        testscript({
          cwd,
          paths: [path],
          output: "",
          runtimeFlags: ["--allow-net"],
          server: { command, url, timeoutMs },
          onResult: () => ran++,
        });
      const fails = async (message: RegExp, ...args: Parameters<typeof run>) =>
        assertMatch(
          (await assertRejects(() => run(...args), Error)).message,
          message,
        );

      await fails(
        /^testscript: the server exited with code 4\n.*:\noops$/,
        "echo oops >&2; exit 4",
      );
      await fails(
        /within 1500 ms \(status 503\)\n.*:\nstarting$/,
        "node busy.mjs",
        "m.js",
        1500,
      );
      await fails(
        /within 300 ms \(.+\)\nthe server has no output$/,
        "exec sleep 30",
        "m.js",
        300,
      );
      assertEquals(ran, 0, "an example ran without the server");
      await fails(
        /exited with code 3\n.*:\nstarting\nbye$/,
        "node server.mjs",
        "exit.js",
      );
      // Without anything to run, it does not start.
      assertEquals((await run("exit 1", "none.js")).summary.failed, 0);
      // Neither does it for a block that does not run, which is reported.
      const [failure] = (await run("exit 1", "types.ts")).failures;
      assertStringIncludes(failure.message, "TS2322");

      const left = [...Deno.readDirSync(cwd)].map((e) => e.name);
      assertEquals(left.filter((n) => n.startsWith(".testscript-")), []);
      await assertRejects(
        () =>
          testscript({
            cwd,
            output: "",
            server: { command: "true", url: "localhost:1" },
          }),
        Error,
        "server.url must be an HTTP URL",
      );
    });
  },
});

for (const runtime of hasNode ? runtimes : []) {
  Deno.test({
    name: `interrupting the run stops the server (${runtime})`,
    ignore: Deno.build.os === "windows",
    async fn() {
      const port = freePort();
      await withFiles({
        "m.js": documented(
          "js",
          [
            'import { writeFileSync } from "node:fs";',
            'writeFileSync("ready", "");',
            "await new Promise((r) => setTimeout(r, 3000));",
          ].join("\n"),
          "export const a = 1;",
        ),
        "server.mjs": SERVER(port, { child: true }),
        "main.mjs": [
          `import { testscript } from "${new URL(
            "./mod.ts",
            import.meta.url,
          )}";`,
          "await testscript({",
          '  paths: ["m.js"],',
          '  output: "",',
          `  runtimeFlags: ${
            JSON.stringify(runtime === "deno" ? ["--allow-write"] : [])
          },`,
          // Less than one request may take, so that the time left counts.
          `  server: { command: "node server.mjs; exit $?", url: "http://127.0.0.1:${port}/", timeoutMs: 4900 },`,
          "});",
        ].join("\n"),
      }, async (cwd) => {
        const child = new Deno.Command(
          runtime === "deno" ? Deno.execPath() : "node",
          {
            args: [...runtime === "deno" ? ["run", "-A"] : [], "main.mjs"],
            cwd,
            stdout: "null",
            stderr: "inherit",
          },
        ).spawn();
        let exited = false;
        const status = child.status.finally(() => exited = true);
        try {
          // The example runs once the server is ready.
          const ready = async () =>
            await Deno.stat(`${cwd}/ready`).then(() => true, () => false);
          const deadline = performance.now() + 20_000;
          while (!await ready()) {
            assert(!exited, "it exited before the example ran");
            assertLess(performance.now(), deadline, "the example did not run");
            await new Promise((r) => setTimeout(r, 50));
          }
          const pids = (await Deno.readTextFile(`${cwd}/pids`)).split(" ");
          assertEquals(await Promise.all(pids.map(runs)), [true, true]);
          child.kill("SIGINT");
          assertEquals((await status).signal, "SIGINT");
          assertEquals(await Promise.all(pids.map(runs)), [false, false]);
        } finally {
          // SIGTERM, so that it stops the server.
          if (!exited) child.kill("SIGTERM");
          await status;
        }
      });
    },
  });
}

Deno.test({
  name: "the time limit covers the processes an example starts",
  ignore: !hasNode || Deno.build.os === "windows",
  async fn() {
    await withFiles({
      "m.js": documented(
        "js",
        [
          'import { spawn } from "node:child_process";',
          'const p = spawn("sleep", ["20"], { stdio: "inherit" });',
          "console.log(`pid=${p.pid}.`);",
          "setInterval(() => {}, 1000);",
        ].join("\n"),
        "export const a = 1;",
      ),
    }, async (cwd) => {
      const start = performance.now();
      let stdout = "", code = 0;
      await testscript({
        cwd,
        output: "",
        runtime: "node",
        timeoutMs: 2000,
        onResult: (_, r) => ({ stdout, code } = r),
      });
      assertLess(performance.now() - start, 10_000);
      assertEquals(code, 124);
      const pid = Number(stdout.match(/pid=(\d+)\./)?.[1]);
      assertGreaterOrEqual(pid, 1);
      // `ps -p` fails when there is no such process; a zombie is dead too.
      const ps = await new Deno.Command("ps", {
        args: ["-o", "stat=", "-p", String(pid)],
      }).output();
      assertMatch(new TextDecoder().decode(ps.stdout).trim(), /^(Z.*)?$/);
    });
  },
});

Deno.test({
  name: "--tsc may be a relative path",
  ignore: !hasNode || !tsc,
  async fn() {
    await withFiles({
      "src/m.ts": documented("ts", "one();", "export const one = () => 1;"),
      "tsc.sh": `#!/bin/sh\nexec "${tsc}" "$@"\n`,
    }, async (cwd) => {
      await Deno.chmod(`${cwd}/tsc.sh`, 0o755);
      const report = await testscript({
        cwd,
        paths: ["src"],
        output: "",
        runtime: "node",
        tsc: "./tsc.sh",
      });
      assertEquals(report.failures, []);
    });
  },
});
