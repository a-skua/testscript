/**
 * testscript runs the code blocks in your JSDoc comments as tests and writes
 * the documentation, together with every result, to a single HTML file
 * (or the results alone to a JSON file).
 *
 * Three kinds of code blocks run:
 *
 * - `ts` / `js` (also `tsx`, `jsx`): run as a module that imports the
 *   documented module's exports. It passes when it exits normally; its
 *   stdout and stderr appear in the report.
 * - `test`: one call per line, `(arguments): expected`, checked against the
 *   documented function.
 *
 * ```ts ignore
 * import { testscript } from "jsr:@a-skua/testscript";
 *
 * const { summary } = await testscript({ paths: ["src"], output: "test.html" });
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
  hostRuntime,
  type Program,
  removeProgram,
  type Runner,
  type Runtime,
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

export type { Failure, Format, Runtime, Summary };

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
  /** How many examples run at the same time. */
  concurrency?: number;
  /** Time limit of one example in milliseconds. Defaults to 60 000. */
  timeoutMs?: number;
  /** Title of the report. */
  title?: string;
  /** Called after each example finishes. */
  onResult?: (job: Job, result: JobResult) => void;
}

/** What {@link testscript} returns. */
export interface Report {
  summary: Summary;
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

/** Turns `p` into an absolute, normalized, slash-separated path. */
export function resolvePath(cwd: string, p: string): string {
  const base = cwd.replaceAll("\\", "/").replace(/\/?$/, "/");
  const s = p.replaceAll("\\", "/");
  const url = new URL(
    encodeURI(s),
    s.startsWith("/") ? "file:///" : new URL(encodeURI(base), "file:///"),
  );
  return decodeURIComponent(url.pathname).replace(/(.)\/$/, "$1");
}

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
 */
export async function testscript(options: Options = {}): Promise<Report> {
  const cwd = resolvePath("/", options.cwd ?? process.cwd());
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
  const results = await runJobs(plan.jobs, {
    cwd,
    runner,
    concurrency: options.concurrency ??
      Math.max(1, Math.min(8, availableParallelism())),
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

async function runJobs(jobs: Job[], opts: RunOptions): Promise<JobResult[]> {
  const results: JobResult[] = new Array(jobs.length);
  const written = await Promise.allSettled(
    jobs.map((job) => writeProgram(opts.runner, job)),
  );
  const programs = written.flatMap((w) =>
    w.status === "fulfilled" ? [w.value] : []
  );
  try {
    for (const w of written) if (w.status === "rejected") throw w.reason;
    // Type check every program at once, then run them without checking.
    const typeErrors = await opts.runner.check(programs, opts.concurrency);
    let next = 0;
    const worker = async () => {
      while (next < programs.length) {
        const i = next++;
        const p = programs[i];
        results[i] = await runJob(p, typeErrors.get(p.file), opts);
        opts.onResult?.(p.job, results[i]);
      }
    };
    await Promise.all(Array.from({ length: opts.concurrency }, worker));
  } finally {
    await Promise.all(programs.map(removeProgram));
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
  const loc = new RegExp(
    `(?:file://)?(?:${escaped(encodeURI(file))}|${escaped(file)}|${
      escaped(name)
    })(?::(\\d+)(?::(\\d+))?|\\((\\d+),(\\d+)\\))?`,
    "g",
  );
  return s.replace(ANSI, "").replace(DENO_HINT, "").replace(NODE_NOISE, "")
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

/** Returns `p` relative to `root` when it is inside it. */
export function relative(root: string, p: string): string {
  const r = root.replace(/\/?$/, "/");
  return p.startsWith(r) ? p.slice(r.length) : p;
}
