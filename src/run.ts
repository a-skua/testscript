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
 */
export function exec(
  cmd: string,
  args: string[],
  opts: { cwd: string; timeoutMs?: number },
): Promise<ExecResult> {
  return new Promise((resolve, reject) => {
    const env: Record<string, string | undefined> = {
      ...process.env,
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
 * Like a type checking run: a snippet with type errors does not run, while
 * cases still run so that the report shows each result. Either way the job
 * fails.
 */
async function runChecked(
  job: Job,
  typeErrors: string,
  run: () => Promise<ExecResult>,
): Promise<ExecResult> {
  if (typeErrors && job.kind === "snippet") {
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
 * // Paths are not URLs
 * ("/a b", "c d.ts"): "/a b/c d.ts"
 * ("/a#b", "c?d%20.ts"): "/a#b/c?d%20.ts"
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
    while (lines.at(-1) === "") lines.pop();
    found.set(file, [...found.get(file) ?? [], lines.join("\n")]);
  }
  if (found.size === 0) return undefined;
  return new Map(files.map((f) => [f, found.get(f)?.join("\n\n") ?? ""]));
}

/**
 * Gives each error in the output of `deno check` or tsc to the program it is
 * in, or returns `undefined` when some output is not an error in a program.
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
 */
export async function createRunner(
  opts: RunnerOptions,
  needsCheck: boolean,
): Promise<Runner> {
  return opts.runtime === "deno"
    ? await denoRunner(opts)
    : await nodeRunner(opts, needsCheck);
}

function executable(runtime: Runtime): string {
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
  const checkFlags = opts.flags.filter((f) => !DENO_PERMISSION_FLAG.test(f));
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
      const run = { cwd: opts.cwd, timeoutMs: opts.timeoutMs };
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
  // "Version 5.9.3"
  const version = line.match(/\d+\.\d+\.\d+\S*/)?.[0];
  if (!version || Number(version.split(".")[0]) < 5) {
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
    const types = !base && await findUp(dir, "node_modules/@types/node");
    const config = {
      ...(base ? { extends: base } : {}),
      compilerOptions: {
        ...(base ? {} : DEFAULT_OPTIONS),
        ...(types ? { types: ["node"] } : {}),
        ...FORCED_OPTIONS,
      },
      include: [],
      files: files.map(basename),
    };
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
    exec(node, nodeArgs(file), { cwd: opts.cwd, timeoutMs: opts.timeoutMs });

  return {
    description,
    // .mts/.mjs are modules whatever the package.json "type" says.
    ext: (ext) => ext === ".ts" ? ".mts" : ext === ".js" ? ".mjs" : ext,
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

/** Writes a job's program. `harness` is where a `cases` job finds its harness. */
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
