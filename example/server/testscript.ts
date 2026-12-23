/**
 * Runs the examples in api.md against server.ts:
 *
 * ```sh
 * deno run -A example/server/testscript.ts
 * ```
 *
 * @module
 */

import process from "node:process";
import { testscript } from "@askua/testscript";

const { summary, failures, outputPath } = await testscript({
  cwd: import.meta.dirname,
  paths: ["api.md"],
  runtimeFlags: ["--allow-net=127.0.0.1:4321"],
  server: {
    command: "deno run --allow-net=127.0.0.1:4321 server.ts",
    url: "http://127.0.0.1:4321/health",
    reuseExisting: !process.env.CI,
  },
});

for (const f of failures) console.error(`${f.file}:${f.line} ${f.message}`);
console.log(`${summary.passed} passed, ${summary.failed} failed`);
console.log(`report: ${outputPath}`);
if (summary.failed > 0) process.exitCode = 1;
