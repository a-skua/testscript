/**
 * testscript runs the code blocks in your JSDoc comments as tests and writes
 * the documentation, together with every result, to a single HTML file
 * (or the results alone to a JSON file).
 *
 * It runs under Deno and Node.js, and can run the examples with either.
 *
 * This page and the one of
 * [`@askua/testscript/cli`](https://jsr.io/@askua/testscript/doc/cli) are the
 * specification of testscript: what they do not describe may change.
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
 * `"commonjs"`. JSR cannot give npm packages a `bin`, so there is no
 * `testscript` command; a script in `package.json` helps:
 * `"testscript": "node node_modules/@askua/testscript/cli.js src"`.
 *
 * See [`@askua/testscript/cli`](https://jsr.io/@askua/testscript/doc/cli) for
 * the options and the files that are documented.
 *
 * ## What is documented
 *
 * All the files given go into one report. In each file:
 *
 * - The JSDoc comment with `@module`, at the top, documents the module. It is
 *   shown as `(module)`.
 * - A JSDoc comment on a declaration documents it: a function, class, method,
 *   property, constructor, getter, setter, interface, type, enum, namespace
 *   or variable. They are named like `foo`, `Point`, `Point.origin` (static)
 *   and `Point#norm` (instance).
 *
 * ## Code blocks that run
 *
 * | Language                  | What runs                         | Passes when                            |
 * | ------------------------- | --------------------------------- | -------------------------------------- |
 * | `ts`, `typescript`, `tsx` | The block, after type checking it | It exits normally                      |
 * | `js`, `javascript`, `jsx` | The block                         | It exits normally                      |
 * | `test`                    | One call of the function per line | Every result equals the expected value |
 *
 * - Each block is a program of its own and runs in a process of its own. The
 *   program is written next to the documented file, as a hidden
 *   `.testscript-…` file, so that relative imports work; it is removed
 *   afterwards.
 * - Add `ignore` after the language, as in `ts ignore`, to show a block
 *   without running it. Blocks in other languages are only shown.
 * - Stack traces and type errors point at the lines of the documented file,
 *   not of the program.
 *
 * ## `ts` and `js` blocks
 *
 * - They import the documented module's exports automatically, like
 *   `deno test --doc`. A name the block imports or declares itself wins.
 * - Type-only exports are imported with `import { type X }` in TypeScript,
 *   and not at all in JavaScript.
 * - The default export and names re-exported by `export * from` are not
 *   imported.
 * - What they print to stdout and stderr appears in the report.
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
 * - A returned promise is awaited first.
 * - `throws` expects the call to throw or reject.
 * - Results are compared by structure, not by identity: the prototypes must
 *   be the same, and `Map`, `Set`, `Date`, `RegExp`, `URL`, `ArrayBuffer` and
 *   `NaN` are compared by content. Map keys and Set elements that are objects
 *   are compared by structure too. Private fields such as `#x` cannot be read
 *   from outside, so they are not compared.
 * - The function must be an exported function, an exported variable holding
 *   a function, or a static method of an exported class. Anything else, such
 *   as an instance method or a function that is not exported, is an error:
 *   use a `ts` block for it.
 * - A line that is not a valid case fails the block, but the other cases
 *   still run.
 * - A type error fails the block, but the cases still run, so that the report
 *   shows each result.
 * - Write each case on one line. The HTML report breaks long calls and
 *   expected values into lines at the elements of arrays and objects and at
 *   arguments.
 *
 * ## `pretest` blocks
 *
 * To use more than the module's exports in the cases, import or declare it in
 * a `ts` or `js` block marked `pretest`:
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
 * - It goes before the cases of every `test` block in the same comment, or in
 *   the whole file when it is in the `@module` comment, and runs once for each
 *   of those blocks. It does not change `ts` and `js` blocks.
 * - The `@module` comment's `pretest` blocks come first, then the
 *   declaration's, each in the order they are written, then the cases.
 * - In the cases, its names win over the module's exports. The function under
 *   test is still the documented one, even if a `pretest` declares its name.
 * - Two `pretest` blocks that declare the same name are an error.
 * - Names it declares may go unused.
 * - It is always type checked as TypeScript, even when marked `js`. `tsx` and
 *   `jsx` blocks cannot be `pretest`.
 * - An error in it (a syntax error, a name declared twice, a type error or an
 *   exception) fails every `test` block that uses it, at the line of the
 *   `pretest`. With only type errors, the cases still run.
 * - A `pretest` that no `test` block uses is an error. A `test` block marked
 *   `ignore` counts as using it.
 * - Marked `ignore` too, it goes into no `test` block.
 * - The report shows it, but does not count it and the JSON report leaves it
 *   out, unless it fails or is ignored.
 *
 * ## Type checking
 *
 * - The runtime's type checker checks TypeScript examples: Deno's own
 *   TypeScript, or under Node.js your `tsc`. Turn it off with
 *   {@linkcode Options.check} or `--no-check`.
 * - Every program is checked at once before any of them runs, so global
 *   declarations such as `declare global` in one example are seen by the
 *   others.
 * - A `ts` block with a type error does not run.
 *
 * ## Runtimes
 *
 * {@linkcode Options.runtime} (`--runtime`) chooses what runs the examples:
 * `deno` or `node`, by default the runtime running testscript. That one runs
 * them itself; the other one is the `deno` or `node` on the `PATH`.
 *
 * - The examples run in the working directory, with `NO_COLOR=1` and without
 *   `FORCE_COLOR`.
 * - {@linkcode Options.runtimeFlags}, or the arguments after `--` on the
 *   command line, go to each `deno run` or `node`.
 * - An example that takes longer than {@linkcode Options.timeoutMs} (60
 *   seconds by default) is killed with every process it started, and fails
 *   with the exit code 124.
 *
 * ### Deno
 *
 * - Examples run with `deno run --no-prompt` and without permissions. Grant
 *   them with the runtime flags, e.g. `--allow-read`.
 * - `deno check` gets the runtime flags too, but for the permission flags.
 *
 * ### Node.js
 *
 * - Examples are **not** sandboxed.
 * - TypeScript runs by type stripping, which needs Node.js 22.18+ or 23.6+.
 *   Syntax it cannot remove, such as `enum`, `namespace` and parameter
 *   properties, does not run, in the documented files either: pass
 *   `--experimental-transform-types` after `--`, or do without it.
 * - The programs are ES modules whatever `package.json` says, but the
 *   documented files must be ES modules too.
 * - `tsc` 5.0 or later type checks the examples: {@linkcode Options.tsc}
 *   (`--tsc`), otherwise the nearest `node_modules/.bin/tsc`, otherwise `tsc`
 *   on the `PATH`. Without one, testscript stops with an error, unless no
 *   example is TypeScript or type checking is off.
 * - The programs of each directory are checked with a temporary
 *   `tsconfig.json` that extends the nearest one. Without one, it is strict
 *   and uses `@types/node` if it is installed.
 * - `tsx` and `jsx` blocks do not run.
 * - Files whose names contain `#`, `?` or `%` need `--no-check`: `tsc` cannot
 *   resolve their imports.
 *
 * ## Reports
 *
 * {@linkcode Options.format} (`--format`) chooses one of two:
 *
 * - `html`, the default: the documentation, its Markdown rendered, with the
 *   results. Code, signatures and the tables of `test` blocks are
 *   highlighted. The report has no JavaScript.
 * - `json`: the results only, for CI, other tools and AI agents. It is the
 *   default when the output ends with `.json`.
 *
 * Both are made from the same results, so they agree on what passed. The JSON
 * looks like this:
 *
 * ```jsonc
 * {
 *   "version": 1, // goes up only when the shape changes incompatibly
 *   "meta": {
 *     "title": "…",
 *     "root": "/abs/path",
 *     "generatedAt": "2026-12-11T00:00:00.000Z",
 *     "runtime": "Deno 2.8.2 · TypeScript 6.0.3"
 *   },
 *   "status": "fail", // "pass", "fail", or "" when nothing ran
 *   "summary": {
 *     "passed": 10,
 *     "failed": 7,
 *     "ignored": 1,
 *     "casesPassed": 22,
 *     "casesFailed": 5
 *   },
 *   "files": [{
 *     "path": "example/failing.ts", // relative to root
 *     "status": "fail",
 *     // The blocks that run: ts, js and test, with "ignored" for ignored ones
 *     "blocks": [{
 *       "symbol": "double", // "(module)" for the @module comment
 *       "line": 17, // the block's first line, from 1
 *       "lang": "test",
 *       "info": "test",
 *       "code": "(1): 2\n(3): 6\n(4): 8",
 *       "status": "fail",
 *       "durationMs": 230.5,
 *       "stdout": "…",
 *       "stderr": "…",
 *       "error": "…", // only when there is one
 *       "cases": [{
 *         "line": 18,
 *         "call": "double(3)",
 *         "expected": "6",
 *         "actual": "7",
 *         "status": "fail"
 *       }],
 *       "caseErrors": [{
 *         "line": 36,
 *         "source": "(\"7\" 42",
 *         "message": "unbalanced parentheses"
 *       }]
 *     }]
 *   }],
 *   "failures": [{
 *     "file": "example/failing.ts",
 *     "line": 17,
 *     "symbol": "double",
 *     "message": "double(3): expected 6, got 7"
 *   }]
 * }
 * ```
 *
 * ## Changes
 *
 * Given a unified diff ({@linkcode Options.diff}, `--diff`), the report
 * marks what it changes, for example what a pull request changes:
 *
 * ```sh
 * git diff origin/main | deno run -A jsr:@askua/testscript/cli --diff - src
 * ```
 *
 * - Any unified diff works: `git diff`, `diff -u`, `hg diff` and so on.
 *   testscript runs no version control itself.
 * - Only the lines of the new version count: those added or changed, and
 *   where lines were removed.
 * - The paths in the diff are relative to wherever it was made, so a path
 *   matches the end of a documented file's path. When it matches no file
 *   as a whole, it is tried without its first component, such as the `a/`
 *   and `b/` of git. The longest match wins.
 * - The HTML report marks the changed files, declarations, text (the text
 *   of tags such as `@param` too), code blocks and their changed lines, and
 *   `test` cases, and counts the changed declarations and module comments.
 *   A declaration changes when anything from its JSDoc comment to its end
 *   does.
 * - The JSON report adds `"changed": true` to the changed files, blocks and
 *   cases.
 * - The diff changes only what is marked: every example still runs.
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
 * ## Limitations
 *
 * - Each block starts a process, which takes time when there are many.
 * - Windows paths are not tested.
 *
 * @module
 */

import { readdir, readFile, stat, writeFile } from "node:fs/promises";
import { availableParallelism } from "node:os";
import process from "node:process";
import {
  createRunner,
  forEachConcurrently,
  hostRuntime,
  type Program,
  removeFiles,
  resolvePath,
  type Runner,
  type Runtime,
  writeHarness,
  writeProgram,
} from "./src/run.ts";
import { isSkippedDir, isSource, reportFormat } from "./src/files.ts";
import { relative, tidyOutput } from "./src/output.ts";
import {
  type Failure,
  type Format,
  type Job,
  type JobResult,
  loadCore,
  type Summary,
} from "./src/wasm.ts";

export { relative, resolvePath };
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
  /**
   * A unified diff, such as the output of `git diff` or `diff -u`. The
   * report marks what it changes. See "Changes" above.
   */
  diff?: string;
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

async function collect(path: string, out: string[], explicit: boolean) {
  const st = await stat(path);
  if (st.isFile()) {
    if (explicit || isSource(basename(path))) out.push(path);
    return;
  }
  if (!st.isDirectory()) return;
  const entries: string[] = [];
  for (const e of await readdir(path, { withFileTypes: true })) {
    if (e.isDirectory() ? isSkippedDir(e.name) : e.name.startsWith(".")) {
      continue;
    }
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
  const format = options.format ?? reportFormat(options.output);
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
  }, { format, diff: options.diff });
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
