/**
 * Which files testscript documents, and which report it writes.
 *
 * Paths given explicitly are always documented. These rules apply to the
 * files and directories found while searching a directory.
 *
 * @module
 */

import type { Format } from "./wasm.ts";

const SOURCE_EXT = /\.(ts|tsx|mts|js|jsx|mjs|md|markdown)$/;
const SKIP_FILE = /(\.d\.ts|[._]test\.(ts|tsx|mts|js|jsx|mjs))$|^\.testscript-/;
const SKIP_DIR = new Set(["node_modules", "vendor", "coverage"]);

/**
 * Whether a file found in a directory is documented, by its name.
 *
 * ```test
 * ("math.ts"): true
 * ("App.tsx"): true
 * ("index.mts"): true
 * ("util.js"): true
 * ("App.jsx"): true
 * ("index.mjs"): true
 * ```
 *
 * @example Markdown files
 * ```test
 * ("README.md"): true
 * ("guide.markdown"): true
 * ```
 *
 * @example Other extensions
 * ```test
 * ("index.cts"): false
 * ("data.json"): false
 * ```
 *
 * @example Declarations and tests
 * ```test
 * ("types.d.ts"): false
 * ("math_test.ts"): false
 * ("math.test.mjs"): false
 * ```
 *
 * @example Hidden files, including testscript's temporary files
 * ```test
 * (".eslintrc.js"): false
 * (".testscript-123-0a1b2c3d-job1.ts"): false
 * ```
 */
export function isSource(name: string): boolean {
  return !name.startsWith(".") && SOURCE_EXT.test(name) &&
    !SKIP_FILE.test(name);
}

/**
 * Whether a directory found in a directory is left out, by its name.
 *
 * ```test
 * ("src"): false
 * ("node_modules"): true
 * ("vendor"): true
 * ("coverage"): true
 * (".git"): true
 * ```
 */
export function isSkippedDir(name: string): boolean {
  return name.startsWith(".") || SKIP_DIR.has(name);
}

/**
 * The report's format when none is given: `json` when the output ends with
 * `.json`, in any case, otherwise `html`.
 *
 * ```test
 * (undefined): "html"
 * ("report.html"): "html"
 * ("test.json"): "json"
 * ("OUT.JSON"): "json"
 * ("json"): "html"
 * ```
 */
export function reportFormat(output?: string): Format {
  return output?.toLowerCase().endsWith(".json") ? "json" : "html";
}
