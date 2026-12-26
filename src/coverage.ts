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

import { mkdtemp, readdir, readFile, realpath, rm } from "node:fs/promises";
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

/**
 * Starts measuring the coverage of the examples that `runtime` runs.
 *
 * @example What it reads besides the records of the examples
 * ```ts
 * import { writeFile } from "node:fs/promises";
 * import process from "node:process";
 * import { pathToFileURL } from "node:url";
 * import { startCoverage } from "./coverage.ts";
 *
 * // Nothing ran: Deno has nothing to count.
 * const deno = await startCoverage("deno", process.cwd());
 * console.log(await deno.collect([]));
 * // What `deno coverage` cannot read is an error.
 * await writeFile(`${deno.env.DENO_COVERAGE_DIR}/broken.json`, "{");
 * await deno.collect([]).catch((e) => console.log(e.message.split("\n")[0]));
 * await deno.dispose();
 *
 * // Node.js: other files and modules that are not files are left out. A
 * // documented file that is gone is found by its path alone.
 * const node = await startCoverage("node", process.cwd());
 * const dir = node.env.NODE_V8_COVERAGE;
 * const gone = "/no/such/file.ts";
 * await writeFile(`${dir}/notes.txt`, "");
 * await writeFile(
 *   `${dir}/coverage-1.json`,
 *   JSON.stringify({
 *     result: [
 *       { url: "node:fs", functions: [] },
 *       { url: pathToFileURL(gone).href, functions: [] },
 *     ],
 *   }),
 * );
 * console.log(await node.collect([{ path: gone, text: "" }]));
 * await node.dispose();
 * ```
 */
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
  // Node.js records the real path of a module, which differs from the
  // documented file's when a symbolic link leads to it. The same file may
  // then be documented twice, by itself and through the link.
  const byPath = new Map<string, V8File[]>();
  const found: V8File[] = [];
  const index = (path: string, file: V8File) => {
    const list = byPath.get(path) ?? [];
    if (!list.includes(file)) byPath.set(path, [...list, file]);
  };
  for (const f of files) {
    const file: V8File = { path: f.path, text: f.text, runs: [] };
    found.push(file);
    index(f.path, file);
    try {
      index(resolvePath("/", await realpath(f.path)), file);
    } catch {
      // Removed since: Node.js cannot have run it.
    }
  }
  for (const name of (await readdir(dir)).sort()) {
    if (!name.endsWith(".json")) continue;
    const data = JSON.parse(
      await readFile(`${dir}/${name}`, "utf8"),
    ) as NodeCoverageFile;
    for (const script of data.result ?? []) {
      if (!script.url.startsWith("file:")) continue;
      const matches = byPath.get(resolvePath("/", fileURLToPath(script.url)));
      if (!matches) continue;
      const run: CoverageRange[] = [];
      for (const fn of script.functions) {
        for (const r of fn.ranges) {
          run.push({ start: r.startOffset, end: r.endOffset, count: r.count });
        }
      }
      for (const file of matches) file.runs.push(run);
    }
  }
  return { v8: found.filter((f) => f.runs.length > 0) };
}
