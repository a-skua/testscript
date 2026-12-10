/**
 * testscript runs the code blocks in your JSDoc comments as tests and writes
 * the documentation, together with every result, to a single HTML file
 * (or the results alone to a JSON file).
 *
 * It runs under Deno and Node.js, and can run the examples with either.
 *
 * ## Quick start
 *
 * Write examples in the JSDoc comment of an exported function, say `add` in
 * `add.ts`:
 *
 * ````md
 * Adds two numbers.
 *
 * ```test
 * (1, 2): 3
 * (3, 4): 7
 * ```
 *
 * @example
 * ```ts
 * console.log(add(1, 2)); // the output appears in the report
 * ```
 * ````
 *
 * Then run the command line interface. It writes `test.html` and exits with 1
 * if anything failed.
 *
 * ```sh
 * deno run -A jsr:@askua/testscript/cli add.ts
 * ```
 *
 * With Node.js, install the package and TypeScript 5.0 or later (used to type
 * check the examples), then run the installed file:
 *
 * ```sh
 * npx jsr add -D @askua/testscript
 * npm install -D typescript
 * node node_modules/@askua/testscript/cli.js add.ts
 * ```
 *
 * This needs Node.js 22.18+ or 23.6+. The documented files must be ES modules:
 * set `"type": "module"` in `package.json`, which `npm init` may have set to
 * `"commonjs"`.
 *
 * See [`@askua/testscript/cli`](https://jsr.io/@askua/testscript/doc/cli) for
 * the options.
 *
 * ## Code blocks that run
 *
 * | Language                  | What runs                         | Passes when                            |
 * | ------------------------- | --------------------------------- | -------------------------------------- |
 * | `ts`, `typescript`, `tsx` | The block, after type checking it | It exits normally                      |
 * | `js`, `javascript`, `jsx` | The block                         | It exits normally                      |
 * | `test`                    | One call of the function per line | Every result equals the expected value |
 *
 * - `ts` and `js` blocks import the documented module's exports automatically.
 * - Add `ignore` after the language to show a block without running it. Blocks
 *   in other languages are only shown.
 * - `tsx` and `jsx` blocks do not run under Node.js.
 *
 * ## `test` blocks
 *
 * Each line is `(arguments): expected`. Both sides are any expressions:
 *
 * ```test ignore
 * // Lines starting with // are comments.
 * (1, 2): 3
 * ([1, 2]): { sum: 3 }
 * ("not a number"): throws
 * ```
 *
 * - Results are compared by structure, not by identity.
 * - A returned promise is awaited first.
 * - `throws` expects the call to throw or reject.
 * - The function must be exported, or be a static method. Use a `ts` block for
 *   instance methods.
 *
 * To use more than the module's exports in the cases, import or declare it in
 * a `ts` block marked `pretest`:
 *
 * ````md
 * ```ts pretest
 * import { ok } from "@askua/core/result";
 * ```
 *
 * ```test
 * ([]): ok({ debit: [], credit: [] })
 * ```
 * ````
 *
 * It runs once before the cases of every `test` block in the same comment, or
 * in the whole file when it is in the `@module` comment.
 *
 * ## Permissions
 *
 * Under Deno, examples run without permissions. Grant them with
 * {@linkcode Options.runtimeFlags}, or after `--` on the command line. Under
 * Node.js, examples are **not** sandboxed.
 *
 * ## Use as a library
 *
 * Add the package with `deno add jsr:@askua/testscript` or
 * `npx jsr add @askua/testscript`.
 *
 * ```ts
 * import { testscript } from "@askua/testscript";
 *
 * const { summary, failures } = await testscript({
 *   paths: ["src"],
 *   output: "test.html",
 * });
 * for (const f of failures) console.error(`${f.file}:${f.line} ${f.message}`);
 * console.log(summary.failed === 0 ? "ok" : "failed");
 * ```
 *
 * @module
 */

import { readdir, readFile, stat, writeFile } from "node:fs/promises";
import { availableParallelism } from "node:os";
import process from "node:process";
import {
  createRunner,
  forEachConcurrently,
  HARNESS_FRAME,
  hostRuntime,
  type Program,
  removeFiles,
  resolvePath,
  type Runner,
  type Runtime,
  writeHarness,
  writeProgram,
} from "./src/run.ts";
import {
  type Failure,
  type Format,
  type Job,
  type JobResult,
  loadCore,
  type Summary,
} from "./src/wasm.ts";

export { resolvePath };
export type { Failure, Format, Job, JobResult, Runtime, Summary };

/** Options of {@link testscript}. */
export interface Options {
  /** Files or directories to document. Defaults to the current directory. */
  paths?: string[];
  /**
   * Where to write the report. Defaults to `test.html`, or `test.json` when
   * `format` is `json`. Empty: no file.
   */
  output?: string;
  /**
   * The report's format: `html` (the documentation with the results) or
   * `json` (the results only). Defaults to `json` when `output` ends with
   * `.json`, otherwise `html`.
   */
  format?: Format;
  /** The working directory. Defaults to the current directory. */
  cwd?: string;
  /**
   * What runs the examples. Defaults to the runtime testscript runs under.
   *
   * - `deno`: `deno run --check`, without permissions.
   * - `node`: `node` (TypeScript by type stripping), type checked with
   *   `tsc` beforehand. Not sandboxed.
   */
  runtime?: Runtime;
  /** Extra flags for `deno run` or `node`, e.g. `["--allow-read"]`. */
  runtimeFlags?: string[];
  /** Type check TypeScript examples. Defaults to `true`. */
  check?: boolean;
  /**
   * The `tsc` to type check with under Node.js. Defaults to the nearest
   * `node_modules/.bin/tsc`, then `tsc` on the `PATH`.
   */
  tsc?: string;
  /**
   * How many examples run at the same time: a positive integer. Defaults to
   * the available parallelism, up to 8.
   */
  concurrency?: number;
  /** Time limit of one example in milliseconds. Defaults to 60 000. */
  timeoutMs?: number;
  /** Title of the report. Defaults to one made from the directory's name. */
  title?: string;
  /** Called after each example finishes. */
  onResult?: (job: Job, result: JobResult) => void;
}

/** What {@link testscript} returns. */
export interface Report {
  /** How many code blocks and test cases passed and failed. */
  summary: Summary;
  /** What failed, empty if everything passed. */
  failures: Failure[];
  /** The report's format. */
  format: Format;
  /** The report, as HTML or JSON. */
  content: string;
  /** The absolute path the report was written to, if any. */
  outputPath?: string;
  /** The documented files. */
  files: string[];
}

const SOURCE_EXT = /\.(ts|tsx|mts|js|jsx|mjs)$/;
const SKIP_FILE = /(\.d\.ts|[._]test\.(ts|tsx|mts|js|jsx|mjs))$|^\.testscript-/;
const SKIP_DIR = new Set(["node_modules", "vendor", "coverage"]);

async function collect(path: string, out: string[], explicit: boolean) {
  const st = await stat(path);
  if (st.isFile()) {
    if (
      explicit || (SOURCE_EXT.test(path) && !SKIP_FILE.test(basename(path)))
    ) {
      out.push(path);
    }
    return;
  }
  if (!st.isDirectory()) return;
  const entries: string[] = [];
  for (const e of await readdir(path, { withFileTypes: true })) {
    if (e.name.startsWith(".")) continue;
    if (e.isDirectory() && SKIP_DIR.has(e.name)) continue;
    entries.push(e.name);
  }
  entries.sort();
  for (const name of entries) await collect(`${path}/${name}`, out, false);
}

function basename(p: string): string {
  return p.slice(p.lastIndexOf("/") + 1);
}

/**
 * Documents and tests the given files, then writes the report.
 *
 * Failing examples do not reject the promise: look at `summary.failed` or
 * `failures`. It rejects when the run itself is impossible, e.g. when a path
 * does not exist or there is no `tsc` to type check with under Node.js.
 *
 * @example Write an HTML report
 * ```ts
 * import { testscript } from "@askua/testscript";
 *
 * const report = await testscript({ paths: ["src"] });
 * console.log(report.outputPath, report.summary);
 * ```
 *
 * @example Get the results as JSON without writing a file
 * ```ts
 * import { testscript } from "@askua/testscript";
 *
 * const { content } = await testscript({
 *   paths: ["src"],
 *   format: "json",
 *   output: "",
 * });
 * console.log(JSON.parse(content).status);
 * ```
 *
 * @example Let the examples read files (Deno)
 * ```ts
 * import { testscript } from "@askua/testscript";
 *
 * await testscript({ paths: ["src"], runtimeFlags: ["--allow-read"] });
 * ```
 *
 * @param options What to document and how to run it.
 * @returns The outcome and the report.
 */
export async function testscript(options: Options = {}): Promise<Report> {
  const concurrency = options.concurrency ??
    Math.max(1, Math.min(8, availableParallelism()));
  if (!Number.isInteger(concurrency) || concurrency < 1) {
    throw new Error("testscript: concurrency must be a positive integer");
  }
  const cwd = resolvePath(process.cwd(), options.cwd ?? ".");
  const format = options.format ??
    (options.output?.toLowerCase().endsWith(".json") ? "json" : "html");
  const output = options.output ?? `test.${format}`;
  const files: string[] = [];
  for (const p of options.paths?.length ? options.paths : ["."]) {
    await collect(resolvePath(cwd, p), files, true);
  }
  const outputPath = output ? resolvePath(cwd, output) : undefined;

  const core = await loadCore();
  const inputs = await Promise.all(
    files.map(async (path) => ({ path, text: await readFile(path, "utf8") })),
  );
  const { json, plan } = core.plan(inputs);

  const timeoutMs = options.timeoutMs ?? 60_000;
  const runner = await createRunner({
    runtime: options.runtime ?? hostRuntime(),
    check: options.check ?? true,
    flags: options.runtimeFlags ?? [],
    cwd,
    timeoutMs,
    tsc: options.tsc,
  }, plan.jobs.some((j) => j.ext === ".ts" || j.ext === ".tsx"));
  const results = await runJobs(plan.jobs, plan.harness, {
    cwd,
    runner,
    concurrency,
    timeoutMs,
    onResult: options.onResult,
  });

  const out = core.render(json, results, {
    title: options.title ?? `${basename(cwd) || "testscript"} — testscript`,
    root: cwd,
    generatedAt: new Date().toISOString(),
    runtime: runner.description,
  }, format);
  if (outputPath) await writeFile(outputPath, out.content);
  return {
    summary: out.summary,
    failures: out.failures ?? [],
    format,
    content: out.content,
    outputPath,
    files,
  };
}

interface RunOptions {
  cwd: string;
  runner: Runner;
  concurrency: number;
  timeoutMs: number;
  onResult?: (job: Job, result: JobResult) => void;
}

async function runJobs(
  jobs: Job[],
  harness: string,
  opts: RunOptions,
): Promise<JobResult[]> {
  const results: JobResult[] = new Array(jobs.length);
  const temporary: string[] = [];
  try {
    const harnesses = await writeHarness(opts.runner, jobs, harness, temporary);
    const written = await Promise.allSettled(
      jobs.map((job) => writeProgram(opts.runner, job, harnesses.get(job.dir))),
    );
    const programs = written.flatMap((w) =>
      w.status === "fulfilled" ? [w.value] : []
    );
    temporary.push(...programs.map((p) => p.file));
    for (const w of written) if (w.status === "rejected") throw w.reason;
    // Type check every program at once, then run them without checking.
    const typeErrors = await opts.runner.check(programs, opts.concurrency);
    await forEachConcurrently(programs, opts.concurrency, async (p, i) => {
      results[i] = await runJob(p, typeErrors.get(p.file), opts);
      opts.onResult?.(p.job, results[i]);
    });
  } finally {
    await removeFiles(temporary);
  }
  return results;
}

async function runJob(
  { job, file }: Program,
  typeErrors: string | undefined,
  opts: RunOptions,
): Promise<JobResult> {
  const start = performance.now();
  const r = await opts.runner.run(job, file, typeErrors);
  const tidy = (s: string) => tidyOutput(s, file, job, opts.cwd);
  let stderr = tidy(r.stderr);
  if (r.timedOut) stderr += `\ntimed out after ${opts.timeoutMs} ms`;
  return {
    id: job.id,
    code: r.timedOut ? 124 : r.code,
    stdout: tidy(r.stdout),
    stderr,
    durationMs: performance.now() - start,
  };
}

// deno-lint-ignore no-control-regex
const ANSI = /\x1b\[[0-9;]*m/g;
const DENO_HINT = /^[ \t]*(info|hint): .*\n?/gm;
/** Node's footer and the frames of its internals. */
const NODE_NOISE = /^Node\.js v\d.*\n?|^[ \t]+at .*\(?node:internal\/.*\n?/gm;

/**
 * Makes the messages about a generated program point at the documentation:
 * `file:///dir/.testscript-1-job3.ts:5:7` (Deno, Node.js) and
 * `.testscript-1-job3.mts(5,7)` (tsc) become `math.ts:42:7`.
 */
function tidyOutput(s: string, file: string, job: Job, cwd: string): string {
  const shown = relative(cwd, job.file);
  const escaped = (x: string) => x.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const name = basename(file);
  const url = encodeURI(file).replace(/[?#]/g, encodeURIComponent);
  const loc = new RegExp(
    `(?:file://)?(?:${escaped(url)}|${escaped(file)}|${
      escaped(name)
    })(?::(\\d+)(?::(\\d+))?|\\((\\d+),(\\d+)\\))?`,
    "g",
  );
  return s.replace(ANSI, "").replace(DENO_HINT, "").replace(NODE_NOISE, "")
    .replace(HARNESS_FRAME, "")
    .replace(loc, (
      _,
      colonLine?: string,
      colonCol?: string,
      tscLine?: string,
      tscCol?: string,
    ) => {
      const line = colonLine ?? tscLine;
      const col = colonCol ?? tscCol;
      if (line === undefined) return shown;
      const src = job.lines?.[Number(line) - 1];
      if (!src) return `${shown}:${job.line} (generated line ${line})`;
      return col === undefined ? `${shown}:${src}` : `${shown}:${src}:${col}`;
    });
}

/**
 * Returns `p` relative to `root` when it is inside it.
 *
 * ```test
 * ("/a", "/a/b/c.ts"): "b/c.ts"
 * ("/a/", "/a/b/c.ts"): "b/c.ts"
 * // Outside of root
 * ("/a", "/ab/c.ts"): "/ab/c.ts"
 * ```
 */
export function relative(root: string, p: string): string {
  const r = root.replace(/\/?$/, "/");
  return p.startsWith(r) ? p.slice(r.length) : p;
}
