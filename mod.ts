/**
 * testscript runs the code blocks in your JSDoc comments as tests and writes
 * the documentation, together with every result, to a single HTML file.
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

import {
  type Failure,
  type Job,
  type JobResult,
  loadCore,
  type Summary,
} from "./src/wasm.ts";

export type { Failure, Summary };

/** Options of {@link testscript}. */
export interface Options {
  /** Files or directories to document. Defaults to the current directory. */
  paths?: string[];
  /** Where to write the report. Defaults to `test.html`. Empty: no file. */
  output?: string;
  /** The working directory. Defaults to `Deno.cwd()`. */
  cwd?: string;
  /** Extra flags for `deno run`, e.g. `["--allow-read"]`. */
  denoFlags?: string[];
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
  /** The report as HTML. */
  html: string;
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
  const stat = await Deno.stat(path);
  if (stat.isFile) {
    if (
      explicit || (SOURCE_EXT.test(path) && !SKIP_FILE.test(basename(path)))
    ) {
      out.push(path);
    }
    return;
  }
  if (!stat.isDirectory) return;
  const entries: string[] = [];
  for await (const e of Deno.readDir(path)) {
    if (e.name.startsWith(".")) continue;
    if (e.isDirectory && SKIP_DIR.has(e.name)) continue;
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
  const cwd = resolvePath("/", options.cwd ?? Deno.cwd());
  const output = options.output ?? "test.html";
  const files: string[] = [];
  for (const p of options.paths?.length ? options.paths : ["."]) {
    await collect(resolvePath(cwd, p), files, true);
  }
  const outputPath = output ? resolvePath(cwd, output) : undefined;

  const core = await loadCore();
  const inputs = await Promise.all(
    files.map(async (path) => ({ path, text: await Deno.readTextFile(path) })),
  );
  const { json, plan } = core.plan(inputs);

  const results = await runJobs(plan.jobs, {
    cwd,
    denoFlags: options.denoFlags ?? [],
    concurrency: options.concurrency ??
      Math.max(1, Math.min(8, navigator.hardwareConcurrency ?? 4)),
    timeoutMs: options.timeoutMs ?? 60_000,
    onResult: options.onResult,
  });

  const out = core.render(json, results, {
    title: options.title ?? `${basename(cwd) || "testscript"} — testscript`,
    root: cwd,
    generatedAt: new Date().toISOString(),
    runtime:
      `Deno ${Deno.version.deno} · TypeScript ${Deno.version.typescript}`,
  });
  if (outputPath) await Deno.writeTextFile(outputPath, out.html);
  return {
    summary: out.summary,
    failures: out.failures ?? [],
    html: out.html,
    outputPath,
    files,
  };
}

interface RunOptions {
  cwd: string;
  denoFlags: string[];
  concurrency: number;
  timeoutMs: number;
  onResult?: (job: Job, result: JobResult) => void;
}

async function runJobs(jobs: Job[], opts: RunOptions): Promise<JobResult[]> {
  const results: JobResult[] = new Array(jobs.length);
  let next = 0;
  const worker = async () => {
    while (next < jobs.length) {
      const i = next++;
      results[i] = await runJob(jobs[i], opts);
      opts.onResult?.(jobs[i], results[i]);
    }
  };
  await Promise.all(Array.from({ length: opts.concurrency }, worker));
  return results;
}

const decoder = new TextDecoder();
const RESULT_MARKER = "\x00testscript:result:";
const TYPE_ERROR = /TS\d+ \[ERROR\]|Type checking failed/;

async function runJob(job: Job, opts: RunOptions): Promise<JobResult> {
  // The program sits next to the documented file so that relative imports
  // (and the import of the file itself) resolve like they would there.
  const name = `.testscript-${Deno.pid}-${job.id}${job.ext}`;
  const file = `${job.dir}/${name}`;
  await Deno.writeTextFile(file, job.code);
  const start = performance.now();
  try {
    const cmd = new Deno.Command(Deno.execPath(), {
      args: [
        "run",
        "--check",
        "--quiet",
        "--no-prompt",
        ...opts.denoFlags,
        file,
      ],
      cwd: opts.cwd,
      env: { NO_COLOR: "1" },
      stdin: "null",
      stdout: "piped",
      stderr: "piped",
    });
    const child = cmd.spawn();
    let timedOut = false;
    const timer = setTimeout(() => {
      timedOut = true;
      try {
        child.kill("SIGKILL");
      } catch { /* already exited */ }
    }, opts.timeoutMs);
    let out = await child.output();
    clearTimeout(timer);
    const firstStderr = decoder.decode(out.stderr);
    const firstCode = out.code;
    if (
      job.kind === "cases" && !timedOut && out.code !== 0 &&
      !decoder.decode(out.stdout).includes(RESULT_MARKER) &&
      TYPE_ERROR.test(firstStderr)
    ) {
      // Type checking failed. Run the cases anyway so that the report still
      // shows each result; the block fails because of the type error.
      out = await new Deno.Command(Deno.execPath(), {
        args: [
          "run",
          "--no-check",
          "--quiet",
          "--no-prompt",
          ...opts.denoFlags,
          file,
        ],
        cwd: opts.cwd,
        env: { NO_COLOR: "1" },
        stdin: "null",
        signal: AbortSignal.timeout(opts.timeoutMs),
      }).output().catch(() => out);
    }
    const tidy = (s: string) => tidyOutput(s, file, job, opts.cwd);
    let stderr = tidy(
      out.code === firstCode && decoder.decode(out.stderr) === firstStderr
        ? firstStderr
        : firstStderr + decoder.decode(out.stderr),
    );
    if (timedOut) stderr += `\ntimed out after ${opts.timeoutMs} ms`;
    return {
      id: job.id,
      code: timedOut ? 124 : firstCode,
      stdout: tidy(decoder.decode(out.stdout)),
      stderr,
      durationMs: performance.now() - start,
    };
  } finally {
    await Deno.remove(file).catch(() => {});
  }
}

// deno-lint-ignore no-control-regex
const ANSI = /\x1b\[[0-9;]*m/g;
const DENO_HINT = /^[ \t]*(info|hint): .*\n?/gm;

/**
 * Makes Deno's messages about a generated program point at the
 * documentation: `file:///dir/.testscript-1-job3.ts:5:7` becomes
 * `math.ts:42:7`.
 */
function tidyOutput(s: string, file: string, job: Job, cwd: string): string {
  const shown = relative(cwd, job.file);
  const escaped = (x: string) => x.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const loc = new RegExp(
    `(?:file://)?(?:${escaped(encodeURI(file))}|${
      escaped(file)
    })(?::(\\d+)(?::(\\d+))?)?`,
    "g",
  );
  return s.replace(ANSI, "").replace(DENO_HINT, "").replace(
    loc,
    (_, line?: string, col?: string) => {
      if (line === undefined) return shown;
      const src = job.lines?.[Number(line) - 1];
      if (!src) return `${shown}:${job.line} (generated line ${line})`;
      return col === undefined ? `${shown}:${src}` : `${shown}:${src}:${col}`;
    },
  );
}

/** Returns `p` relative to `root` when it is inside it. */
export function relative(root: string, p: string): string {
  const r = root.replace(/\/?$/, "/");
  return p.startsWith(r) ? p.slice(r.length) : p;
}
