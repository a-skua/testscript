/**
 * Runs the programs of the core's jobs with Deno or Node.js.
 *
 * Only `node:` built-ins are used, so this module works under both runtimes
 * (the host) and can run the jobs with either of them (the runtime).
 * @module
 */

import { execFile, spawn } from "node:child_process";
import { randomUUID } from "node:crypto";
import { access, rm, writeFile } from "node:fs/promises";
import { posix } from "node:path";
import process from "node:process";
import type { Job } from "./wasm.ts";

/** A runtime that runs the examples. */
export type Runtime = "deno" | "node";

/** The runtime this module is running under. */
export function hostRuntime(): Runtime {
  return "Deno" in globalThis ? "deno" : "node";
}

/** The outcome of a process. */
export interface ExecResult {
  code: number;
  stdout: string;
  stderr: string;
  timedOut: boolean;
}

/**
 * Runs a command to the end and collects its output. Rejects only when the
 * command cannot be started.
 *
 * ```ts
 * import process from "node:process";
 * import { exec } from "./run.ts";
 *
 * const cwd = process.cwd();
 * const js = "Deno" in globalThis ? ["eval"] : ["--input-type=module", "-e"];
 * console.log(await exec(process.execPath, [...js, 'console.log("hi")'], { cwd }));
 * await exec("no-such-command", [], { cwd }).catch((e) => console.log(e.message));
 * ```
 *
 * @example A time limit stops the processes that the command started
 * ```ts
 * import { mkdtemp, rm, writeFile } from "node:fs/promises";
 * import { tmpdir } from "node:os";
 * import process from "node:process";
 * import { exec } from "./run.ts";
 *
 * const dir = await mkdtemp(`${tmpdir()}/testscript-`);
 * const run = "Deno" in globalThis ? ["run", "-A"] : [];
 * const start = (file: string) =>
 *   `spawn(${JSON.stringify(process.execPath)}, ${
 *     JSON.stringify([...run, `${dir}/${file}`])
 *   }, { stdio: "inherit" }).unref();`;
 * const spawn = 'import { spawn } from "node:child_process";';
 * await writeFile(`${dir}/wait.mjs`, "setTimeout(() => {}, 2000);");
 * // Exits at once: then wait.mjs is no longer one of the processes that the
 * // command started, but it still has the output.
 * await writeFile(`${dir}/escape.mjs`, `${spawn}\n${start("wait.mjs")}`);
 * await writeFile(
 *   `${dir}/main.mjs`,
 *   `${spawn}\n${start("wait.mjs")}\n${start("escape.mjs")}
 *   setTimeout(() => {}, 10_000);`,
 * );
 *
 * // It returns soon after the time limit, without waiting for the process
 * // that escaped, and also when `ps` cannot find the processes.
 * const path = process.env.PATH;
 * for (const ps of ["with ps", "without ps"]) {
 *   if (ps === "without ps") process.env.PATH = "";
 *   const begin = performance.now();
 *   const res = await exec(process.execPath, [...run, `${dir}/main.mjs`], {
 *     cwd: dir,
 *     timeoutMs: 500,
 *   });
 *   console.log(ps, res.timedOut, performance.now() - begin < 2000);
 * }
 * process.env.PATH = path;
 * await rm(dir, { recursive: true });
 * ```
 */
export function exec(
  cmd: string,
  args: string[],
  opts: { cwd: string; timeoutMs?: number; env?: Record<string, string> },
): Promise<ExecResult> {
  return new Promise((resolve, reject) => {
    const env: Record<string, string | undefined> = {
      ...process.env,
      ...opts.env,
      NO_COLOR: "1",
    };
    delete env.FORCE_COLOR;
    const child = spawn(cmd, args, {
      cwd: opts.cwd,
      env,
      stdio: ["ignore", "pipe", "pipe"],
    });
    let stdout = "", stderr = "", timedOut = false, settled = false;
    child.stdout.setEncoding("utf8").on("data", (s: string) => stdout += s);
    child.stderr.setEncoding("utf8").on("data", (s: string) => stderr += s);
    const finish = (code: number | null) => {
      clearTimeout(timer);
      if (settled) return;
      settled = true;
      resolve({ code: code ?? 1, stdout, stderr, timedOut });
    };
    const timer = opts.timeoutMs === undefined
      ? undefined
      : setTimeout(async () => {
        timedOut = true;
        const running = child.exitCode === null && child.signalCode === null;
        const pids = running && child.pid ? await descendants(child.pid) : [];
        child.kill("SIGKILL");
        for (const pid of pids) {
          try {
            process.kill(pid, "SIGKILL");
          } catch {
            // It has exited already.
          }
        }
        // "close" waits for every process that inherited the pipes. Do not
        // depend on it: one may have escaped.
        setTimeout(() => {
          if (settled) return;
          finish(child.exitCode);
          child.stdout.destroy();
          child.stderr.destroy();
        }, 500);
      }, opts.timeoutMs);
    child.on("error", (e) => {
      clearTimeout(timer);
      if (settled) return;
      settled = true;
      reject(new Error(`testscript: cannot run ${cmd}: ${e.message}`));
    });
    child.on("close", finish);
  });
}

/**
 * The processes started by `pid`, directly or not. Empty when `ps` is not
 * available. (A process group would do too, but then Ctrl+C would no longer
 * reach the examples.)
 */
function descendants(pid: number): Promise<number[]> {
  return new Promise((resolve) => {
    execFile(
      "ps",
      ["-A", "-o", "pid=,ppid="],
      { timeout: 2000 },
      (error, stdout) => {
        if (error) return resolve([]);
        const rows = String(stdout).trim().split("\n").map((l) =>
          l.trim().split(/\s+/).map(Number)
        );
        const found = [pid];
        for (const parent of found) {
          for (const [p, pp] of rows) if (pp === parent) found.push(p);
        }
        resolve(found.slice(1));
      },
    );
  });
}

/**
 * Calls `fn` for every item, `concurrency` at a time. After a failure no more
 * items are started, and it rejects once the running ones have finished, so
 * that the caller can clean up.
 *
 * ```ts
 * import { forEachConcurrently } from "./run.ts";
 *
 * const started: number[] = [];
 * const finished: number[] = [];
 * await forEachConcurrently([1, 2, 3, 4], 2, async (n) => {
 *   started.push(n);
 *   await new Promise((resolve) => setTimeout(resolve, n * 10));
 *   finished.push(n);
 *   if (n === 1) throw new Error(`${n} failed`);
 * }).catch((e) => console.log(e.message));
 * console.log(started, finished);
 * ```
 */
export async function forEachConcurrently<T>(
  items: T[],
  concurrency: number,
  fn: (item: T, index: number) => Promise<void>,
): Promise<void> {
  let next = 0;
  const errors: unknown[] = [];
  const worker = async () => {
    while (next < items.length && errors.length === 0) {
      const i = next++;
      try {
        await fn(items[i], i);
      } catch (e) {
        errors.push(e);
      }
    }
  };
  await Promise.all(
    Array.from({ length: Math.min(concurrency, items.length) }, worker),
  );
  if (errors.length > 0) throw errors[0];
}

/**
 * A name for a temporary file that no other call of testscript uses, in this
 * process or another.
 */
function tempName(suffix: string): string {
  return `.testscript-${process.pid}-${randomUUID().slice(0, 8)}-${suffix}`;
}

/** How to run the jobs. */
export interface RunnerOptions {
  runtime: Runtime;
  /** Type check TypeScript examples. */
  check: boolean;
  /** Extra flags for `deno run` or `node`. */
  flags: string[];
  /** The working directory the examples run in. */
  cwd: string;
  timeoutMs: number;
  /** The `tsc` to type check with under Node.js. */
  tsc?: string;
  /** Environment variables for the examples, but not the type checker. */
  env?: Record<string, string>;
}

/** A job's program, written to `file`. */
export interface Program {
  job: Job;
  file: string;
}

/**
 * The type errors of each program checked at once, by file: `""` when it has
 * none. A program that is not in the map is type checked when it runs.
 */
export type TypeErrors = Map<string, string>;

/** Runs one job's program, already written to `file`. */
export interface Runner {
  /** The runtime (and type checker) as shown in the report. */
  description: string;
  /** The extension the program should be written with. */
  ext(jobExt: string): string;
  /**
   * Type checks every program at once, which is much faster than checking
   * each one when it runs. Programs whose errors cannot be told apart (e.g.
   * an error in the documented file itself) are left out of the result.
   */
  check(programs: Program[], concurrency: number): Promise<TypeErrors>;
  /**
   * Runs a program. `typeErrors` comes from {@link Runner.check}; when it is
   * `undefined`, the program is type checked here.
   */
  run(job: Job, file: string, typeErrors?: string): Promise<ExecResult>;
}

/**
 * Whether a job runs, given its type errors: a snippet with type errors does
 * not, while cases still run so that the report shows each result. Without a
 * result of the type check it may run.
 */
export function mayRun(job: Job, typeErrors: string | undefined): boolean {
  return !typeErrors || job.kind !== "snippet";
}

/**
 * Like a type checking run: only what {@link mayRun} runs. A job with type
 * errors fails either way.
 */
async function runChecked(
  job: Job,
  typeErrors: string,
  run: () => Promise<ExecResult>,
): Promise<ExecResult> {
  if (!mayRun(job, typeErrors)) {
    return { code: 1, stdout: "", stderr: typeErrors, timedOut: false };
  }
  const res = await run();
  if (!typeErrors) return res;
  return { ...res, code: res.code || 1, stderr: typeErrors + res.stderr };
}

/**
 * Turns `p` into an absolute, normalized, slash-separated path.
 *
 * ```test
 * ("/a/b", "c/../d.ts"): "/a/b/d.ts"
 * ("/a/b", "/x/y"): "/x/y"
 * ("/a/b", "."): "/a/b"
 * ```
 *
 * @example Paths are not URLs
 * ```test
 * ("/a b", "c d.ts"): "/a b/c d.ts"
 * ("/a#b", "c?d%20.ts"): "/a#b/c?d%20.ts"
 * ```
 *
 * @example Backslashes separate directories too
 * ```test
 * ("/a/b", "..\\c\\d.ts"): "/a/c/d.ts"
 * ```
 */
export function resolvePath(cwd: string, p: string): string {
  return posix.resolve(
    "/",
    cwd.replaceAll("\\", "/"),
    p.replaceAll("\\", "/"),
  );
}

function basename(p: string): string {
  return p.slice(p.lastIndexOf("/") + 1);
}

/** How a type checker prints its errors. */
interface ErrorFormat {
  /** Matches the first line of an error. */
  start: RegExp;
  /** Matches lines that belong to no error, e.g. the count of errors. */
  ignore: RegExp;
  /** Whether a line after the first one is still part of the error. */
  continues(line: string): boolean;
  /** Where the error is: the path of the file. */
  locate(lines: string[]): string | undefined;
}

/**
 * Splits a type checker's output into errors and gives each to the program
 * it is in. Returns `undefined` when some output cannot be given to one of
 * the programs.
 */
function attribute(
  output: string,
  files: string[],
  format: ErrorFormat,
): TypeErrors | undefined {
  const errors: string[][] = [];
  for (const line of output.replace(ANSI, "").split("\n")) {
    if (format.start.test(line)) errors.push([line]);
    else if (format.ignore.test(line)) continue;
    else if (errors.length > 0 && format.continues(line)) {
      errors[errors.length - 1].push(line);
    } else return undefined;
  }
  // Generated programs have unique names, whatever the path looks like.
  const byName = new Map(files.map((f) => [basename(f), f]));
  const found = new Map<string, string[]>();
  for (const lines of errors) {
    const where = format.locate(lines);
    const file = where === undefined ? undefined : byName.get(basename(where));
    if (file === undefined) return undefined;
    found.set(file, [...found.get(file) ?? [], lines.join("\n")]);
  }
  if (found.size === 0) return undefined;
  return new Map(files.map((f) => [f, found.get(f)?.join("\n\n") ?? ""]));
}

/**
 * Gives each error in the output of `deno check` or tsc to the program it is
 * in, or returns `undefined` when some output is not an error in a program.
 * Programs without errors get `""`.
 *
 * ```ts pretest
 * const job1 = "/w/.testscript-1-0a1b2c3d-job1.ts";
 * const job2 = "/w/.testscript-1-0a1b2c3d-job2.ts";
 * const mts1 = "/w/.testscript-1-0a1b2c3d-job1.mts";
 * const mts2 = "/w/.testscript-1-0a1b2c3d-job2.mts";
 * ```
 *
 * @example `deno check`: the error, the source line, the marker and the location
 * ```test
 * ("deno", `TS2322 [ERROR]: Bad.\nconst s: string = 1;\n      ~\n    at file://${job1}:2:7\n\nFound 1 error.\n\nerror: Type checking failed.\n`, [job1, job2]): new Map([[job1, `TS2322 [ERROR]: Bad.\nconst s: string = 1;\n      ~\n    at file://${job1}:2:7`], [job2, ""]])
 * ```
 *
 * @example `tsc`: the error and the indented lines after it
 * ```test
 * ("node", ".testscript-1-0a1b2c3d-job2.mts(2,7): error TS2322: Bad.\n  Because.\n", [mts1, mts2]): new Map([[mts1, ""], [mts2, ".testscript-1-0a1b2c3d-job2.mts(2,7): error TS2322: Bad.\n  Because."]])
 * ```
 *
 * @example An error in the documented file
 * ```test
 * ("node", "math.ts(1,7): error TS2322: Bad.\n", [mts1]): undefined
 * ("deno", "TS2322 [ERROR]: Bad.\nconst a = 1;\n    at file:///w/math.ts:1:7\n", [job1]): undefined
 * ```
 *
 * @example Not a type error
 * ```test
 * ("deno", 'error: Module not found "file:///w/x.ts".\n', [job1]): undefined
 * ("node", "error TS5083: Cannot read file '/w/tsconfig.json'.\n", [mts1]): undefined
 * ```
 *
 * @example Failed without saying why
 * ```test
 * ("deno", "", [job1]): undefined
 * ```
 */
export function parseTypeErrors(
  runtime: Runtime,
  output: string,
  files: string[],
): TypeErrors | undefined {
  return attribute(
    output,
    files,
    runtime === "deno" ? DENO_ERRORS : TSC_ERRORS,
  );
}

// deno-lint-ignore no-control-regex
const ANSI = /\x1b\[[0-9;]*m/g;

/** Prefix of the line on which a `cases` program prints its results. */
export const RESULT_MARKER = "\x00testscript:result:";

/**
 * Creates the runner. `needsCheck` tells whether any job is TypeScript, so
 * that a missing type checker is only an error when it would be used.
 *
 * @example Type errors, with each runtime
 * ```ts
 * import { mkdtemp, rm, writeFile } from "node:fs/promises";
 * import { tmpdir } from "node:os";
 * import { testscript } from "../mod.ts";
 *
 * const dir = await mkdtemp(`${tmpdir()}/testscript-`);
 * const fence = "`".repeat(3);
 * // A type error in an example: the programs are checked at once. A `js`
 * // example is not type checked.
 * await writeFile(
 *   `${dir}/block.md`,
 *   `${fence}ts\nconst n: number = "1";\n${fence}\n\n` +
 *     `${fence}js\nconsole.log(1);\n${fence}\n`,
 * );
 * // A type error in the documented file: each program is checked alone, and
 * // the cases still run.
 * await writeFile(
 *   `${dir}/file.ts`,
 *   `/**\n * ${fence}test\n * (1): 2\n * ${fence}\n *\/\n` +
 *     "export const inc = (n: number): number => n + 1;\n" +
 *     "export const s: string = 1;\n",
 * );
 * for (const runtime of ["deno", "node"] as const) {
 *   for (const file of ["block.md", "file.ts"]) {
 *     const { summary } = await testscript({
 *       paths: [`${dir}/${file}`],
 *       output: "",
 *       runtime,
 *     });
 *     console.log(runtime, file, summary);
 *   }
 * }
 *
 * // Without type checking:
 * for (const runtime of ["deno", "node"] as const) {
 *   const { summary } = await testscript({
 *     paths: [`${dir}/block.md`],
 *     output: "",
 *     runtime,
 *     check: false,
 *   });
 *   console.log(runtime, summary);
 * }
 * // A type check that runs out of time fails the examples:
 * const { failures } = await testscript({
 *   paths: [`${dir}/block.md`],
 *   output: "",
 *   runtime: "node",
 *   timeoutMs: 1,
 * });
 * console.log(failures.length);
 * // The project's tsconfig.json applies under Node.js:
 * await writeFile(`${dir}/tsconfig.json`, "{}");
 * console.log((await testscript({
 *   paths: [`${dir}/block.md`],
 *   output: "",
 *   runtime: "node",
 * })).summary);
 * // A tsc that is too old:
 * await writeFile(`${dir}/tsc`, '#!/bin/sh\necho "Version 4.9.5"\n', {
 *   mode: 0o755,
 * });
 * await testscript({
 *   paths: [`${dir}/block.md`],
 *   output: "",
 *   runtime: "node",
 *   tsc: `${dir}/tsc`,
 * }).catch((e) => console.log(e.message));
 * await rm(dir, { recursive: true });
 * ```
 */
export async function createRunner(
  opts: RunnerOptions,
  needsCheck: boolean,
): Promise<Runner> {
  return opts.runtime === "deno"
    ? await denoRunner(opts)
    : await nodeRunner(opts, needsCheck);
}

/** The executable of a runtime: this one's own, or the one on the `PATH`. */
export function executable(runtime: Runtime): string {
  return hostRuntime() === runtime ? process.execPath : runtime;
}

async function firstLines(cmd: string, args: string[], cwd: string) {
  const out = await exec(cmd, args, { cwd, timeoutMs: 30_000 });
  return out.stdout.trim().split("\n");
}

// --- Deno -------------------------------------------------------------------

const DENO_TYPE_ERROR = /TS\d+ \[ERROR\]|Type checking failed/;

/** Permission flags, which `deno run` takes but `deno check` does not. */
const DENO_PERMISSION_FLAG =
  /^(--(allow|deny)-[a-z-]+|-[ARWNES]|--permission-set|-P|--no-prompt)(=.*)?$/;

/**
 * `deno check` errors: `TS2322 [ERROR]: …`, the source line (not indented),
 * a marker and the location, `    at file:///…/x.ts:2:7`.
 */
const DENO_ERRORS: ErrorFormat = {
  start: /^TS\d+ \[ERROR\]: /,
  ignore: /^$|^Found \d+ errors?\.$|^error: Type checking failed\.$/,
  // Any other error (a module not found, …) is not a type error.
  continues: (line) => !line.startsWith("error: "),
  locate(lines) {
    const at = lines.find((l) => /^\s+at file:\/\//.test(l));
    const url = at?.trim().slice(3).replace(/:\d+:\d+$/, "");
    return url && decodeURIComponent(new URL(url).pathname);
  },
};

/**
 * The flags for `deno run` that `deno check` takes too: all but the
 * permission flags.
 *
 * ```test
 * (["--allow-read", "--allow-net=example.com", "-A", "-R", "--deny-env", "--no-prompt"]): []
 * (["-P", "--permission-set=ci"]): []
 * (["--config", "deno.json", "--unstable-kv", "--allow-read"]): ["--config", "deno.json", "--unstable-kv"]
 * ```
 */
export function denoCheckFlags(flags: string[]): string[] {
  return flags.filter((f) => !DENO_PERMISSION_FLAG.test(f));
}

async function denoRunner(opts: RunnerOptions): Promise<Runner> {
  const deno = executable("deno");
  const host = (globalThis as {
    Deno?: { version: { deno: string; typescript: string } };
  }).Deno;
  let description: string;
  if (host) {
    description =
      `Deno ${host.version.deno} · TypeScript ${host.version.typescript}`;
  } else {
    // "deno 2.8.2 (...)", "v8 ...", "typescript 6.0.3"
    const lines = await firstLines(deno, ["--version"], opts.cwd);
    const version = (name: string) =>
      lines.find((l) => l.startsWith(name + " "))?.split(" ")[1] ?? "?";
    description = `Deno ${version("deno")} · TypeScript ${
      version("typescript")
    }`;
  }
  if (!opts.check) description += " · no type check";

  const args = (check: boolean, file: string) => [
    "run",
    check ? "--check" : "--no-check",
    "--quiet",
    "--no-prompt",
    ...opts.flags,
    file,
  ];
  const checkFlags = denoCheckFlags(opts.flags);
  return {
    description,
    ext: (ext) => ext,
    async check(programs) {
      if (!opts.check || programs.length === 0) return new Map();
      const files = programs.map((p) => p.file);
      // Like `deno run`, `deno check` finds the config from the cwd.
      const res = await exec(deno, [
        "check",
        "--quiet",
        ...checkFlags,
        ...files,
      ], {
        cwd: opts.cwd,
        // At most as long as checking them one by one may take.
        timeoutMs: opts.timeoutMs * programs.length,
      });
      if (res.timedOut) return new Map();
      if (res.code === 0) return new Map(files.map((f) => [f, ""]));
      // Errors outside the programs, unknown flags and so on: check each
      // program when it runs, which reports them like before.
      return attribute(res.stderr, files, DENO_ERRORS) ?? new Map();
    },
    async run(job, file, typeErrors) {
      const run = { cwd: opts.cwd, timeoutMs: opts.timeoutMs, env: opts.env };
      if (typeErrors !== undefined) {
        return await runChecked(
          job,
          typeErrors && `${typeErrors}\n\nerror: Type checking failed.\n`,
          () => exec(deno, args(false, file), run),
        );
      }
      const first = await exec(deno, args(opts.check, file), run);
      if (
        job.kind === "cases" && opts.check && !first.timedOut &&
        first.code !== 0 && !first.stdout.includes(RESULT_MARKER) &&
        DENO_TYPE_ERROR.test(first.stderr)
      ) {
        // Type checking failed. Run the cases anyway so that the report
        // still shows each result; the block fails because of the type error.
        const again = await exec(deno, args(false, file), run);
        if (!again.timedOut) {
          return {
            code: first.code,
            stdout: again.stdout,
            stderr: first.stderr + again.stderr,
            timedOut: false,
          };
        }
      }
      return first;
    },
  };
}

// --- Node.js ----------------------------------------------------------------

const TS_EXT = new Set([".ts", ".mts", ".tsx"]);

/** Options a program needs whatever the project's tsconfig.json says. */
const FORCED_OPTIONS = {
  noEmit: true,
  allowImportingTsExtensions: true,
  allowJs: true,
  composite: false,
};

/** Options used when the project has no tsconfig.json. */
const DEFAULT_OPTIONS = {
  strict: true,
  target: "esnext",
  module: "esnext",
  moduleResolution: "bundler",
  skipLibCheck: true,
};

/**
 * The temporary tsconfig.json that type checks `files`, all in one directory,
 * under Node.js. `base` is the project's nearest tsconfig.json, and
 * `nodeTypes` tells whether `@types/node` is installed.
 *
 * It extends the project's tsconfig.json, so that its `types`, `lib`,
 * `strict` and so on apply to the examples too. Without one, it is strict and
 * uses `@types/node` if it is there.
 *
 * ```test
 * ("/p/tsconfig.json", true, ["/p/src/.testscript-1-0a1b2c3d-job1.mts"]): { extends: "/p/tsconfig.json", compilerOptions: { noEmit: true, allowImportingTsExtensions: true, allowJs: true, composite: false }, include: [], files: [".testscript-1-0a1b2c3d-job1.mts"] }
 * (undefined, false, ["/p/.testscript-1-0a1b2c3d-job1.mts"]): { compilerOptions: { strict: true, target: "esnext", module: "esnext", moduleResolution: "bundler", skipLibCheck: true, noEmit: true, allowImportingTsExtensions: true, allowJs: true, composite: false }, include: [], files: [".testscript-1-0a1b2c3d-job1.mts"] }
 * (undefined, true, ["/p/.testscript-1-0a1b2c3d-job1.mts"]): { compilerOptions: { strict: true, target: "esnext", module: "esnext", moduleResolution: "bundler", skipLibCheck: true, types: ["node"], noEmit: true, allowImportingTsExtensions: true, allowJs: true, composite: false }, include: [], files: [".testscript-1-0a1b2c3d-job1.mts"] }
 * ```
 */
export function tsconfig(
  base: string | undefined,
  nodeTypes: boolean,
  files: string[],
): Record<string, unknown> {
  return {
    ...(base ? { extends: base } : {}),
    compilerOptions: {
      ...(base ? {} : DEFAULT_OPTIONS),
      ...(!base && nodeTypes ? { types: ["node"] } : {}),
      ...FORCED_OPTIONS,
    },
    include: [],
    files: files.map(basename),
  };
}

/**
 * The extension of a program under Node.js: `.mts` and `.mjs` are ES modules
 * whatever the `type` in package.json says.
 *
 * ```test
 * (".ts"): ".mts"
 * (".js"): ".mjs"
 * (".tsx"): ".tsx"
 * ```
 */
export function nodeExt(ext: string): string {
  return ext === ".ts" ? ".mts" : ext === ".js" ? ".mjs" : ext;
}

async function exists(p: string): Promise<boolean> {
  return await access(p).then(() => true, () => false);
}

/** Finds `name` in `dir` or the nearest directory above it. */
async function findUp(dir: string, name: string): Promise<string | undefined> {
  for (let d = dir;; d = d.slice(0, d.lastIndexOf("/")) || "/") {
    const p = `${d === "/" ? "" : d}/${name}`;
    if (await exists(p)) return p;
    if (d === "/") return undefined;
  }
}

interface Tsc {
  cmd: string;
  version: string;
}

/**
 * The version in the first line of `tsc --version`, if it is 5.0 or later.
 *
 * ```test
 * ("Version 5.0.4"): "5.0.4"
 * ("Version 7.0.2"): "7.0.2"
 * ("Version 6.0.0-dev.20260101"): "6.0.0-dev.20260101"
 * ("Version 4.9.5"): undefined
 * ("command not found"): undefined
 * ```
 */
export function tscVersion(line: string): string | undefined {
  const version = line.match(/\d+\.\d+\.\d+\S*/)?.[0];
  return version && Number(version.split(".")[0]) >= 5 ? version : undefined;
}

async function findTsc(opts: RunnerOptions): Promise<Tsc> {
  let cmd = opts.tsc ?? await findUp(opts.cwd, "node_modules/.bin/tsc") ??
    "tsc";
  // tsc runs in the directories of the documented files, not in the cwd.
  if (/[\\/]/.test(cmd)) cmd = resolvePath(opts.cwd, cmd);
  const help =
    "install TypeScript 5.0 or later (npm i -D typescript), pass --tsc <path>, or pass --no-check";
  let line: string;
  try {
    line = (await firstLines(cmd, ["--version"], opts.cwd))[0];
  } catch {
    throw new Error(
      `testscript: type checking with Node.js needs tsc, but "${cmd}" cannot be run: ${help}`,
    );
  }
  const version = tscVersion(line);
  if (!version) {
    throw new Error(
      `testscript: "${cmd}" is ${line || "not tsc"}; ${help}`,
    );
  }
  return { cmd, version };
}

async function nodeRunner(
  opts: RunnerOptions,
  needsCheck: boolean,
): Promise<Runner> {
  const node = executable("node");
  const nodeVersion = hostRuntime() === "node"
    ? process.version
    : (await firstLines(node, ["--version"], opts.cwd))[0];
  const tsc = opts.check && needsCheck ? await findTsc(opts) : undefined;
  const description = `Node.js ${nodeVersion.replace(/^v/, "")} · ${
    tsc ? `TypeScript ${tsc.version} (tsc)` : "no type check"
  }`;
  const nodeArgs = (file: string) => [
    "--disable-warning=ExperimentalWarning",
    ...opts.flags,
    file,
  ];

  /**
   * Type checks `files` (in `dir`) with a temporary tsconfig.json that
   * extends the project's, so its `types`, `lib` and so on apply to the
   * examples too. `configFile` is where to write it.
   */
  const check = async (
    tsc: Tsc,
    dir: string,
    files: string[],
    configFile: string,
    timeoutMs: number,
  ) => {
    const base = await findUp(dir, "tsconfig.json");
    const nodeTypes = !base &&
      await findUp(dir, "node_modules/@types/node") !== undefined;
    const config = tsconfig(base, nodeTypes, files);
    await writeFile(configFile, JSON.stringify(config));
    try {
      return await exec(
        tsc.cmd,
        ["-p", basename(configFile), "--pretty", "false"],
        { cwd: dir, timeoutMs },
      );
    } finally {
      await rm(configFile, { force: true });
    }
  };
  const isTS = (file: string) => TS_EXT.has(file.slice(file.lastIndexOf(".")));
  const run = (file: string) =>
    exec(node, nodeArgs(file), {
      cwd: opts.cwd,
      timeoutMs: opts.timeoutMs,
      env: opts.env,
    });

  return {
    description,
    ext: nodeExt,
    async check(programs, concurrency) {
      const errors: TypeErrors = new Map();
      if (!tsc) return errors;
      // One tsc per directory: each directory gets the same tsconfig.json
      // (and the same place for it) as when its programs are checked alone.
      const groups = new Map<string, string[]>();
      for (const { job, file } of programs) {
        if (!isTS(file)) continue;
        groups.set(job.dir, [...groups.get(job.dir) ?? [], file]);
      }
      await forEachConcurrently([...groups], concurrency, async (group) => {
        const [dir, files] = group;
        const res = await check(
          tsc,
          dir,
          files,
          `${dir}/${tempName("check.tsconfig.json")}`,
          opts.timeoutMs * files.length,
        );
        if (res.timedOut) return;
        const found = res.code === 0
          ? new Map(files.map((f) => [f, ""]))
          : attribute(res.stdout + res.stderr, files, TSC_ERRORS);
        for (const [f, e] of found ?? []) errors.set(f, e && `${e}\n`);
      });
      return errors;
    },
    async run(job, file, typeErrors) {
      if (typeErrors === undefined && tsc && isTS(file)) {
        const res = await check(
          tsc,
          job.dir,
          [file],
          `${file}.tsconfig.json`,
          opts.timeoutMs,
        );
        if (res.timedOut) return res;
        typeErrors = res.code === 0 ? "" : res.stdout + res.stderr;
      }
      return await runChecked(job, typeErrors ?? "", () => run(file));
    },
  };
}

/** tsc errors: `x.mts(2,7): error TS2322: …` and indented lines after it. */
const TSC_START = /^(\S.*?)\(\d+,\d+\): error TS\d+: /;
const TSC_ERRORS: ErrorFormat = {
  start: TSC_START,
  ignore: /^$/,
  continues: (line) => /^\s/.test(line),
  locate: (lines) => lines[0].match(TSC_START)?.[1],
};

/** Matches the stack frames of the harness. */
export const HARNESS_FRAME =
  /^[ \t]+at .*\.testscript-[\w-]+-harness\.m?ts\b.*\n?/gm;

/**
 * Writes the harness to every directory with `cases` jobs, and returns its
 * path by directory. `created` gets the paths before anything is written, so
 * that the caller can clean up.
 */
export async function writeHarness(
  runner: Runner,
  jobs: Job[],
  harness: string,
  created: string[],
): Promise<Map<string, string>> {
  const dirs = new Set(
    jobs.filter((j) => j.kind === "cases").map((j) => j.dir),
  );
  const files = new Map(
    [...dirs].map((
      dir,
    ) => [dir, `${dir}/${tempName("harness" + runner.ext(".ts"))}`]),
  );
  created.push(...files.values());
  const written = await Promise.allSettled(
    created.map((f) => writeFile(f, harness)),
  );
  for (const w of written) if (w.status === "rejected") throw w.reason;
  return files;
}

/**
 * Writes a job's program. `harness` is where a `cases` job finds its harness.
 *
 * @example When a program or a harness cannot be written, the run rejects
 * ```ts
 * import { mkdir, rm, writeFile } from "node:fs/promises";
 * import { tmpdir } from "node:os";
 * import process from "node:process";
 * import { testscript } from "../mod.ts";
 *
 * // Here the programs' paths would be too long, while the documented file's
 * // is not: Linux takes paths of up to 4095 bytes, macOS of up to 1023.
 * const max = process.platform === "darwin" ? 1023 : 4095;
 * const root = `${tmpdir()}/testscript-${crypto.randomUUID()}`;
 * let dir = root;
 * while (dir.length < max - 10) dir += `/${"d".repeat(200)}`;
 * dir = dir.slice(0, max - 10);
 * await mkdir(dir, { recursive: true });
 * const fence = "`".repeat(3);
 * const blocks = {
 *   program: `${fence}ts\nconsole.log(1);\n${fence}\n`,
 *   harness: `${fence}ts pretest\nconst id = (n: number) => n;\n${fence}\n\n` +
 *     `${fence}test\nid(1): 1\n${fence}\n`,
 * };
 * for (const [what, text] of Object.entries(blocks)) {
 *   await writeFile(`${dir}/a.md`, text);
 *   await testscript({ paths: [`${dir}/a.md`], output: "" })
 *     .catch((e) => console.log(what, e.code));
 * }
 * await rm(root, { recursive: true });
 * ```
 */
export async function writeProgram(
  runner: Runner,
  job: Job,
  harness?: string,
): Promise<Program> {
  // The program sits next to the documented file so that relative imports
  // (and the import of the file itself) resolve like they would there.
  const file = `${job.dir}/${tempName(job.id + runner.ext(job.ext))}`;
  let code = job.code;
  if (job.kind === "cases" && harness !== undefined) {
    // At the end, so that the lines stay the same and the documented module is
    // evaluated first.
    code += `import { run as __testscript_run } from "./${
      basename(harness)
    }";\n`;
  }
  await writeFile(file, code);
  return { job, file };
}

/** Removes the temporary files. */
export async function removeFiles(files: string[]): Promise<void> {
  await Promise.all(files.map((f) => rm(f, { force: true })));
}
