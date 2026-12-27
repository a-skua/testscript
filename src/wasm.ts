/**
 * Loads the Go/WebAssembly core of testscript.
 * @module
 */

import { Buffer } from "node:buffer";
import "../lib/wasm_exec.js";
import wasmGzipBase64 from "../lib/testscript_wasm.ts";

/** A source file to document, as the core expects it. */
export interface Input {
  /** Absolute, slash-separated path. */
  path: string;
  text: string;
}

/** A program the core asks the host to run for one code block. */
export interface Job {
  /** Identifies the job within a run. */
  id: string;
  /** Directory to write the program to: the documented file's directory. */
  dir: string;
  /** File extension of the program, e.g. `.ts`. */
  ext: string;
  /** Source of the program, without the import `cases` jobs need to run. */
  code: string;
  /** `snippet` passes when it exits with 0; `cases` prints its own results. */
  kind: "snippet" | "cases";
  /** The documented file. */
  file: string;
  /** 1-based line of the code block in the documented file. */
  line: number;
  /** `lines[i]` is the documented file's line of line `i + 1` of `code`. */
  lines: number[] | null;
}

/** The documentation model and the jobs to run. */
export interface Plan {
  files: unknown[];
  jobs: Job[];
  /** The module whose `run` the code of `cases` jobs needs. */
  harness: string;
}

/** The outcome of running one job. */
export interface JobResult {
  /** The {@link Job}'s `id`. */
  id: string;
  /** Exit code: 0 on success, 124 on a timeout. */
  code: number;
  /** What the program wrote to its standard output. */
  stdout: string;
  /** What the program wrote to its standard error. */
  stderr: string;
  /** How long it ran, in milliseconds. */
  durationMs: number;
}

/** Information about the run shown in the report. */
export interface Meta {
  title: string;
  /** The version of testscript that made the report. */
  testscriptVersion: string;
  root: string;
  generatedAt: string;
  runtime: string;
}

/**
 * Counts of outcomes. `passed` and `failed` count tests: a `ts` or `js` block
 * is one test, and each line of a `test` block is one.
 */
export interface Summary {
  /** Tests that passed. */
  passed: number;
  /**
   * Tests that failed, and files that could not be documented. Every line of
   * a `test` block that could not run has failed. A `test` block that failed
   * although every line passed, as on a type error, is one failed test.
   */
  failed: number;
  /** Code blocks marked `ignore`. */
  ignored: number;
  /** Lines of `test` blocks that passed when they ran. */
  casesPassed: number;
  /**
   * Lines of `test` blocks that failed when they ran, could not be parsed, or
   * have no result although their block ran, as when it crashed.
   */
  casesFailed: number;
}

/** A failing code block. */
export interface Failure {
  /** The documented file, relative to the working directory if inside it. */
  file: string;
  /** 1-based line of the code block, or 0 if the whole file failed. */
  line: number;
  /** The documented declaration, or `(module)`. */
  symbol: string;
  /** What went wrong. */
  message: string;
}

/** Formats of the report. */
export type Format = "html" | "json";

/** A V8 coverage range. Offsets are in UTF-16 code units. */
export interface CoverageRange {
  start: number;
  end: number;
  count: number;
}

/** The V8 coverage of one documented file (Node.js). */
export interface V8File {
  /** Absolute, slash-separated path. */
  path: string;
  /** The file's source, which the offsets are of. */
  text: string;
  /** The ranges of each process that loaded the file. */
  runs: CoverageRange[][];
}

/** What the runtime recorded of the code the examples ran. */
export interface CoverageInput {
  /** The output of `deno coverage --lcov` (Deno). */
  lcov?: string;
  /** The V8 coverage of the documented files (Node.js). */
  v8?: V8File[];
}

/** How many lines of code the examples ran. */
export interface CoverageStats {
  /** Lines that have code. */
  lines: number;
  /** Lines that ran at least once. */
  covered: number;
}

/** How to render the report. */
export interface RenderOptions {
  format: Format;
  /** A unified diff whose changes the report marks. */
  diff?: string;
  /** Coverage to show in the report. */
  coverage?: CoverageInput;
}

/** What rendering returns. */
export interface RenderOutput {
  /** The report in the requested format. */
  content: string;
  summary: Summary;
  failures: Failure[] | null;
  /** Set when {@linkcode RenderOptions.coverage} was. */
  coverage?: CoverageStats;
}

/** The functions the Wasm module exports. */
export interface Core {
  /** Parses the inputs and returns the plan as JSON plus the parsed plan. */
  plan(inputs: Input[]): { json: string; plan: Plan };
  /** Renders the report for a plan (as returned by `plan`) and its results. */
  render(
    planJSON: string,
    results: JobResult[],
    meta: Meta,
    options: RenderOptions,
  ): RenderOutput;
}

interface RawCore {
  plan(inputs: string): string;
  render(plan: string, results: string, meta: string, options: string): string;
}

/** The `Go` class that lib/wasm_exec.js installs on globalThis. */
interface GoRuntime {
  importObject: WebAssembly.Imports;
  run(instance: WebAssembly.Instance): Promise<void>;
}

const globals = globalThis as unknown as {
  Go: new () => GoRuntime;
  __testscript?: RawCore;
};

/** Decodes and decompresses the embedded Wasm core. */
async function wasmBytes(): Promise<ArrayBuffer> {
  const gz = new Uint8Array(Buffer.from(wasmGzipBase64, "base64"));
  const stream = new Blob([gz]).stream().pipeThrough(
    new DecompressionStream("gzip"),
  );
  return await new Response(stream).arrayBuffer();
}

function unwrap<T>(out: string): T {
  const res = JSON.parse(out) as { ok?: T; error?: string };
  if (res.error !== undefined) throw new Error(`testscript core: ${res.error}`);
  return res.ok as T;
}

let core: Promise<Core> | undefined;

/**
 * Instantiates the Wasm core once and returns it.
 *
 * @example What the core cannot read is an error
 * ```ts
 * import { loadCore, type Meta } from "./wasm.ts";
 *
 * const core = await loadCore();
 * const meta: Meta = {
 *   title: "",
 *   testscriptVersion: "",
 *   root: "/",
 *   generatedAt: "",
 *   runtime: "",
 * };
 * for (const call of [
 *   () => core.plan([{ path: 1 } as never]),
 *   () => core.render("{", [], meta, { format: "json" }),
 * ]) {
 *   try {
 *     call();
 *   } catch (e) {
 *     console.log((e as Error).message);
 *   }
 * }
 * ```
 */
export function loadCore(): Promise<Core> {
  core ??= (async () => {
    const go = new globals.Go();
    const { instance } = await WebAssembly.instantiate(
      await wasmBytes(),
      go.importObject,
    );
    // run() resolves only when the Go program exits, which it never does:
    // main() blocks to keep serving calls.
    go.run(instance);
    const raw = globals.__testscript;
    if (!raw) throw new Error("testscript: the Wasm core did not start");
    return {
      plan(inputs) {
        const out = JSON.parse(raw.plan(JSON.stringify(inputs))) as {
          ok?: Plan;
          error?: string;
        };
        if (out.error !== undefined) {
          throw new Error(`testscript core: ${out.error}`);
        }
        return { json: JSON.stringify(out.ok), plan: out.ok as Plan };
      },
      render(planJSON, results, meta, options) {
        return unwrap<RenderOutput>(
          raw.render(
            planJSON,
            JSON.stringify(results),
            JSON.stringify(meta),
            JSON.stringify(options),
          ),
        );
      },
    };
  })();
  return core;
}
