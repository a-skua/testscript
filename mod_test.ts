import { parseArgs } from "./cli.ts";
import { relative, resolvePath, testscript } from "./mod.ts";

function assertEquals(actual: unknown, expected: unknown) {
  const a = JSON.stringify(actual), e = JSON.stringify(expected);
  if (a !== e) throw new Error(`expected ${e}, got ${a}`);
}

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
  assertEquals(args.quiet, true);
  assertEquals(args.denoFlags, ["--allow-read"]);
});

Deno.test("example/math.ts passes", async () => {
  const report = await testscript({
    paths: [new URL("./example", import.meta.url).pathname],
    output: "",
  });
  assertEquals(report.failures, []);
  assertEquals(report.summary.failed, 0);
  if (report.summary.passed < 10) throw new Error("too few examples ran");
  if (!report.html.includes("example/math.ts")) {
    throw new Error("report lacks the file");
  }
});

Deno.test("failures are reported", async () => {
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
    const report = await testscript({ paths: [dir], cwd: dir, output: "" });
    assertEquals(report.summary.failed, 2);
    assertEquals(report.summary.casesPassed, 1);
    assertEquals(
      report.failures.map((f) => [f.file, f.line, f.symbol]),
      [["m.ts", 3, "inc"], ["m.ts", 8, "inc"]],
    );
    assertEquals(report.failures[0].message, "inc(2): expected 3, got 0");
    // The temporary programs are removed.
    const names = [];
    for await (const e of Deno.readDir(dir)) names.push(e.name);
    assertEquals(names, ["m.ts"]);
  } finally {
    await Deno.remove(dir, { recursive: true });
  }
});
