import {
  assert,
  assertEquals,
  assertGreaterOrEqual,
  assertMatch,
  assertNotMatch,
  assertStringIncludes,
  assertThrows,
} from "@std/assert";
import { parseArgs } from "./cli.ts";
import { relative, resolvePath, type Runtime, testscript } from "./mod.ts";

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

Deno.test("resolvePath", () => {
  assertEquals(resolvePath("/a/b", "c/../d.ts"), "/a/b/d.ts");
  assertEquals(resolvePath("/a/b", "/x/y"), "/x/y");
  assertEquals(resolvePath("/a/b", "."), "/a/b");
  assertEquals(resolvePath("/a b", "c d.ts"), "/a b/c d.ts");
  assertEquals(relative("/a", "/a/b/c.ts"), "b/c.ts");
  assertEquals(relative("/a", "/ab/c.ts"), "/ab/c.ts");
});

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
  assertThrows(
    () => parseArgs(["--runtime", "bun"]),
    Error,
    "--runtime must be deno or node",
  );
});

for (const runtime of runtimes) {
  Deno.test(`example/math.ts passes (${runtime})`, async () => {
    const report = await testscript({
      paths: [new URL("./example/math.ts", import.meta.url).pathname],
      output: "",
      ...runtimeOptions(runtime),
    });
    assertEquals(report.failures, []);
    assertEquals(report.summary.failed, 0);
    assertGreaterOrEqual(report.summary.passed, 10, "too few examples ran");
    assertStringIncludes(report.content, "example/math.ts");
  });

  Deno.test(`example/failing.ts fails as documented (${runtime})`, async () => {
    const report = await testscript({
      paths: [new URL("./example/failing.ts", import.meta.url).pathname],
      cwd: new URL(".", import.meta.url).pathname,
      output: "",
      ...runtimeOptions(runtime),
    });
    const s = report.summary;
    assertEquals(
      [s.passed, s.failed, s.casesPassed, s.casesFailed],
      [0, 7, 5, 5],
    );
    assertEquals(
      report.failures.map((f) => [f.line, f.symbol]),
      [
        [17, "double"],
        [30, "parsePositive"],
        [51, "userName"],
        [58, "userName"],
        [74, "yen"],
        [81, "yen"],
        [88, "yen"],
      ],
    );
    assertEquals(report.failures[0].message, "double(3): expected 6, got 7");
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
    assertEquals(json.version, 1);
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
