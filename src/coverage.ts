/**
 * Measures which code of the documented files the examples run.
 *
 * Each example runs in a process of its own, which writes what it ran to a
 * temporary directory: Deno with `DENO_COVERAGE_DIR`, Node.js with
 * `NODE_V8_COVERAGE`. Afterwards, `deno coverage --lcov` turns Deno's into
 * lines, while Node.js's V8 ranges go to the core, which counts the lines
 * from the statements of each file.
 * @module
 */

import { mkdtemp, readdir, readFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { fileURLToPath } from "node:url";
import { exec, executable, resolvePath, type Runtime } from "./run.ts";
import type { CoverageInput, CoverageRange, Input, V8File } from "./wasm.ts";

/** Coverage being measured. */
export interface Coverage {
  /** Environment variables for the processes of the examples. */
  env: Record<string, string>;
  /** Reads what the examples recorded about the documented files. */
  collect(files: Input[]): Promise<CoverageInput>;
  /** Removes the temporary directory. */
  dispose(): Promise<void>;
}

/** Starts measuring the coverage of the examples that `runtime` runs. */
export async function startCoverage(
  runtime: Runtime,
  cwd: string,
): Promise<Coverage> {
  const dir = await mkdtemp(`${tmpdir()}/testscript-coverage-`);
  const dispose = () => rm(dir, { recursive: true, force: true });
  if (runtime === "deno") {
    return {
      env: { DENO_COVERAGE_DIR: dir },
      collect: async () => ({ lcov: await denoLCOV(dir, cwd) }),
      dispose,
    };
  }
  return {
    env: { NODE_V8_COVERAGE: dir },
    collect: (files) => nodeCoverage(dir, files),
    dispose,
  };
}

/** The programs that testscript writes and removes. */
const PROGRAM = "\\.testscript-";

async function denoLCOV(dir: string, cwd: string): Promise<string> {
  if ((await readdir(dir)).length === 0) return ""; // No example ran.
  const res = await exec(executable("deno"), [
    "coverage",
    dir,
    "--lcov",
    `--exclude=${PROGRAM}`,
  ], { cwd });
  if (res.code !== 0) {
    throw new Error(`testscript: deno coverage failed: ${res.stderr.trim()}`);
  }
  return res.stdout;
}

/** What Node.js writes for each process, as far as testscript reads it. */
interface NodeCoverageFile {
  result?: {
    url: string;
    functions: {
      ranges: { startOffset: number; endOffset: number; count: number }[];
    }[];
  }[];
}

async function nodeCoverage(
  dir: string,
  files: Input[],
): Promise<CoverageInput> {
  const byPath = new Map<string, V8File>();
  for (const f of files) {
    byPath.set(f.path, { path: f.path, text: f.text, runs: [] });
  }
  for (const name of (await readdir(dir)).sort()) {
    if (!name.endsWith(".json")) continue;
    const data = JSON.parse(
      await readFile(`${dir}/${name}`, "utf8"),
    ) as NodeCoverageFile;
    for (const script of data.result ?? []) {
      if (!script.url.startsWith("file:")) continue;
      const file = byPath.get(resolvePath("/", fileURLToPath(script.url)));
      if (!file) continue;
      const run: CoverageRange[] = [];
      for (const fn of script.functions) {
        for (const r of fn.ranges) {
          run.push({ start: r.startOffset, end: r.endOffset, count: r.count });
        }
      }
      file.runs.push(run);
    }
  }
  return { v8: [...byPath.values()].filter((f) => f.runs.length > 0) };
}
