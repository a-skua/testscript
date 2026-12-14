/**
 * Makes the output of the examples point at the documentation.
 *
 * @module
 */

import { HARNESS_FRAME } from "./run.ts";
import type { Job } from "./wasm.ts";

// deno-lint-ignore no-control-regex
const ANSI = /\x1b\[[0-9;]*m/g;
const DENO_HINT = /^[ \t]*(info|hint): .*\n?/gm;
/** Node's footer and the frames of its internals. */
const NODE_NOISE = /^Node\.js v\d.*\n?|^[ \t]+at .*\(?node:internal\/.*\n?/gm;

function basename(p: string): string {
  return p.slice(p.lastIndexOf("/") + 1);
}

/**
 * Returns `p` relative to `root` when it is inside it.
 *
 * ```test
 * ("/a", "/a/b/c.ts"): "b/c.ts"
 * ("/a/", "/a/b/c.ts"): "b/c.ts"
 * ```
 *
 * @example Outside of root
 * ```test
 * ("/a", "/ab/c.ts"): "/ab/c.ts"
 * ```
 */
export function relative(root: string, p: string): string {
  const r = root.replace(/\/?$/, "/");
  return p.startsWith(r) ? p.slice(r.length) : p;
}

/**
 * Cleans up what the program of `job`, written to `file`, printed, and makes
 * its locations point at the documentation, relative to `cwd`.
 *
 * - Colors, Deno's `info:` and `hint:` lines, Node.js's footer and the stack
 *   frames of Node.js's internals and of the harness are removed.
 * - `file:///w/.testscript-…:2:7` (Deno, Node.js) and `.testscript-…(2,7)`
 *   (tsc) become the line in the documented file, here `math.ts:41:7`.
 * - A line that is not in the code block becomes the block's line.
 *
 * ```ts pretest
 * const job = { file: "/w/math.ts", line: 40, lines: [0, 41, 42] };
 * const file = "/w/.testscript-1-0a1b2c3d-job1.ts";
 * ```
 *
 * ```test
 * ("    at file:///w/.testscript-1-0a1b2c3d-job1.ts:2:7\n", file, job, "/w"): "    at math.ts:41:7\n"
 * ("    at /w/.testscript-1-0a1b2c3d-job1.ts:3:1", file, job, "/w"): "    at math.ts:42:1"
 * (".testscript-1-0a1b2c3d-job1.mts(3,5): error TS2322: Bad.", "/w/.testscript-1-0a1b2c3d-job1.mts", job, "/w"): "math.ts:42:5: error TS2322: Bad."
 * ("error in /w/.testscript-1-0a1b2c3d-job1.ts", file, job, "/w"): "error in math.ts"
 * ```
 *
 * @example A generated line
 * ```test
 * ("    at file:///w/.testscript-1-0a1b2c3d-job1.ts:1:1", file, job, "/w"): "    at math.ts:40 (generated line 1)"
 * ```
 *
 * @example Outside of cwd
 * ```test
 * ("    at file:///w/.testscript-1-0a1b2c3d-job1.ts:2:7", file, job, "/v"): "    at /w/math.ts:41:7"
 * ```
 *
 * @example Noise
 * ```test
 * ("\x1b[31merror\x1b[0m: boom\n", file, job, "/w"): "error: boom\n"
 * ("error: boom\n    hint: try again\n", file, job, "/w"): "error: boom\n"
 * ("Error: boom\n    at node:internal/main:1:1\n\nNode.js v24.0.1\n", file, job, "/w"): "Error: boom\n\n"
 * ("Error: boom\n    at run (file:///w/.testscript-1-0a1b2c3d-harness.ts:9:5)\n", file, job, "/w"): "Error: boom\n"
 * ```
 */
export function tidyOutput(
  s: string,
  file: string,
  job: Pick<Job, "file" | "line" | "lines">,
  cwd: string,
): string {
  const shown = relative(cwd, job.file);
  const escaped = (x: string) => x.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const name = basename(file);
  const url = encodeURI(file).replace(/[?#]/g, encodeURIComponent);
  const loc = new RegExp(
    `(?:file://)?(?:${escaped(url)}|${escaped(file)}|${
      escaped(name)
    })(?::(\\d+)(?::(\\d+))?|\\((\\d+),(\\d+)\\))?`,
    "g",
  );
  return s.replace(ANSI, "").replace(DENO_HINT, "").replace(NODE_NOISE, "")
    .replace(HARNESS_FRAME, "")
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
