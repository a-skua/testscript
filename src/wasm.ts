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
  id: string;
  /** Directory to write the program to: the documented file's directory. */
  dir: string;
  /** File extension of the program, e.g. `.ts`. */
  ext: string;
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
}

/** The outcome of running one job. */
export interface JobResult {
  id: string;
  code: number;
  stdout: string;
  stderr: string;
  durationMs: number;
}

/** Information about the run shown in the report. */
export interface Meta {
  title: string;
  root: string;
  generatedAt: string;
  runtime: string;
}

/** Counts of outcomes. */
export interface Summary {
  passed: number;
  failed: number;
  ignored: number;
  casesPassed: number;
  casesFailed: number;
}

/** A failing code block. */
export interface Failure {
  file: string;
  line: number;
  symbol: string;
  message: string;
}

/** Formats of the report. */
export type Format = "html" | "json";

/** What rendering returns. */
export interface RenderOutput {
  /** The report in the requested format. */
  content: string;
  summary: Summary;
  failures: Failure[] | null;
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
    format: Format,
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

/** Instantiates the Wasm core once and returns it. */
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
      render(planJSON, results, meta, format) {
        return unwrap<RenderOutput>(
          raw.render(
            planJSON,
            JSON.stringify(results),
            JSON.stringify(meta),
            JSON.stringify({ format }),
          ),
        );
      },
    };
  })();
  return core;
}
