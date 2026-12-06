/**
 * Runs the programs of the core's jobs with Deno or Node.js.
 *
 * Only `node:` built-ins are used, so this module works under both runtimes
 * (the host) and can run the jobs with either of them (the runtime).
 * @module
 */

import { spawn } from "node:child_process";
import { access, rm, writeFile } from "node:fs/promises";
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
    const timer = opts.timeoutMs === undefined ? undefined : setTimeout(() => {
      timedOut = true;
      child.kill("SIGKILL");
    }, opts.timeoutMs);
    child.on("error", (e) => {
      clearTimeout(timer);
      if (settled) return;
      settled = true;
      reject(new Error(`testscript: cannot run ${cmd}: ${e.message}`));
    });
    child.on("close", (code) => {
      clearTimeout(timer);
      if (settled) return;
      settled = true;
      resolve({ code: code ?? 1, stdout, stderr, timedOut });
    });
  });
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

/** Runs one job's program, already written to `file`. */
export interface Runner {
  /** The runtime (and type checker) as shown in the report. */
  description: string;
  /** The extension the program should be written with. */
  ext(jobExt: string): string;
  run(job: Job, file: string): Promise<ExecResult>;
}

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
  return {
    description,
    ext: (ext) => ext,
    async run(job, file) {
      const run = { cwd: opts.cwd, timeoutMs: opts.timeoutMs };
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
  const cmd = opts.tsc ?? await findUp(opts.cwd, "node_modules/.bin/tsc") ??
    "tsc";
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
   * Type checks `file` with a temporary tsconfig.json that extends the
   * project's, so its `types`, `lib` and so on apply to the examples too.
   */
  const check = async (tsc: Tsc, job: Job, file: string) => {
    const name = file.slice(file.lastIndexOf("/") + 1);
    const base = await findUp(job.dir, "tsconfig.json");
    const types = !base && await findUp(job.dir, "node_modules/@types/node");
    const config = {
      ...(base ? { extends: base } : {}),
      compilerOptions: {
        ...(base ? {} : DEFAULT_OPTIONS),
        ...(types ? { types: ["node"] } : {}),
        ...FORCED_OPTIONS,
      },
      include: [],
      files: [name],
    };
    const configFile = `${file}.tsconfig.json`;
    await writeFile(configFile, JSON.stringify(config));
    try {
      return await exec(tsc.cmd, [
        "-p",
        configFile.slice(configFile.lastIndexOf("/") + 1),
        "--pretty",
        "false",
      ], { cwd: job.dir, timeoutMs: opts.timeoutMs });
    } finally {
      await rm(configFile, { force: true });
    }
  };

  return {
    description,
    // .mts/.mjs are modules whatever the package.json "type" says.
    ext: (ext) => ext === ".ts" ? ".mts" : ext === ".js" ? ".mjs" : ext,
    async run(job, file) {
      let typeErrors = "";
      if (tsc && TS_EXT.has(file.slice(file.lastIndexOf(".")))) {
        const res = await check(tsc, job, file);
        if (res.timedOut) return res;
        if (res.code !== 0) {
          typeErrors = res.stdout + res.stderr;
          // Like `deno run --check`, a snippet with type errors does not
          // run. Cases still run so that the report shows each result.
          if (job.kind === "snippet") {
            return { ...res, stdout: "", stderr: typeErrors };
          }
        }
      }
      const res = await exec(node, nodeArgs(file), {
        cwd: opts.cwd,
        timeoutMs: opts.timeoutMs,
      });
      if (!typeErrors) return res;
      return { ...res, code: res.code || 1, stderr: typeErrors + res.stderr };
    },
  };
}

/** Writes a job's program, runs it and removes it. */
export async function runProgram(
  runner: Runner,
  job: Job,
): Promise<{ file: string; result: ExecResult }> {
  // The program sits next to the documented file so that relative imports
  // (and the import of the file itself) resolve like they would there.
  const name = `.testscript-${process.pid}-${job.id}${runner.ext(job.ext)}`;
  const file = `${job.dir}/${name}`;
  await writeFile(file, job.code);
  try {
    return { file, result: await runner.run(job, file) };
  } finally {
    await rm(file, { force: true });
  }
}
