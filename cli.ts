/**
 * Command line interface of testscript.
 *
 * ```sh
 * # Deno
 * deno run -A jsr:@askua/testscript/cli [options] [paths...] [-- runtime flags]
 * # Node.js, after "npx jsr add -D @askua/testscript"
 * node node_modules/@askua/testscript/cli.js [options] [paths...] [-- runtime flags]
 * ```
 *
 * Paths are files or directories, the current directory by default. All of
 * them go into one report.
 *
 * - A file given is documented, whatever its name. One ending in `.md` or
 *   `.markdown` is read as Markdown.
 * - A directory given is searched for `.ts`, `.tsx`, `.mts`, `.js`, `.jsx`,
 *   `.mjs`, `.md` and `.markdown` files, except `*.d.ts`, tests
 *   (`*_test.ts`, `*.test.js`, ...) and hidden files, and leaves out hidden
 *   directories and `node_modules`, `vendor` and `coverage`. Within a
 *   directory, names are taken in sorted order.
 *
 * | Option                 | Meaning                                                                        |
 * | ---------------------- | ------------------------------------------------------------------------------ |
 * | `-o, --output <file>`  | Report to write (default: `test.html` or `test.json`)                          |
 * | `-f, --format <name>`  | `html` or `json` (default: `json` if the output ends with `.json`)             |
 * | `-r, --runtime <name>` | `deno` or `node` (default: the runtime running testscript)                     |
 * | `--no-check`           | Do not type check TypeScript examples                                          |
 * | `--tsc <path>`         | `tsc` to use under Node.js (default: `node_modules/.bin/tsc`, then the `PATH`) |
 * | `-j, --jobs <n>`       | Examples to run at the same time                                               |
 * | `--timeout <ms>`       | Time limit of one example (default: 60000)                                     |
 * | `--title <text>`       | Title of the report                                                            |
 * | `--diff <file>`        | Mark what a unified diff changes in the report; `-` reads it from stdin        |
 * | `--coverage`           | Show the share of the lines of the documented files that the examples ran      |
 * | `--min-coverage <%>`   | Fail when the examples ran less than this percentage of the lines              |
 * | `-q, --quiet`          | Print only failures and the summary                                            |
 * | `-h, --help`           | Show the help                                                                  |
 *
 * Arguments after `--` go to each `deno run` or `node` that runs an example:
 *
 * ```sh
 * deno run -A jsr:@askua/testscript/cli src -- --allow-read
 * ```
 *
 * For example, to mark what the current branch changes:
 *
 * ```sh
 * git diff origin/main | deno run -A jsr:@askua/testscript/cli --diff - src
 * ```
 *
 * With `--min-coverage`, the run fails when the share of the lines that the
 * examples ran is under the given percentage, for example in CI:
 *
 * ```sh
 * deno run -A jsr:@askua/testscript/cli --min-coverage 80 src
 * ```
 *
 * The share is compared as it is, not rounded down as it is printed, and the
 * run fails too when no documented file ran at all.
 *
 * The exit code is 0 when nothing failed, 1 when an example failed, a path
 * could not be read or the coverage is under `--min-coverage`, and 2 when the
 * arguments are wrong or there is no usable `tsc`.
 *
 * @example What it prints, and the exit code
 * ```ts
 * import { spawnSync } from "node:child_process";
 * import { tmpdir } from "node:os";
 * import process from "node:process";
 *
 * // Runs cli.ts like "deno run -A cli.ts" or "node cli.ts" does, with `input`
 * // on stdin, and prints the exit code with the last line of the output, or
 * // the first one of the errors.
 * function cli(args: string[], input = "", runtime = process.execPath) {
 *   const run = runtime.includes("deno") ? ["run", "-A", "cli.ts"] : ["cli.ts"];
 *   const { status, stdout, stderr } = spawnSync(runtime, [...run, ...args], {
 *     input,
 *     encoding: "utf8",
 *   });
 *   const out = stdout.trim().split("\n").at(-1);
 *   console.log(status, out || stderr.split("\n")[0]);
 * }
 *
 * // Every example passes. The last line says where the report is:
 * cli(["-o", `${tmpdir()}/testscript-cli.html`, "src/files.ts"]);
 * // With `-o ""` it writes none:
 * cli(["-q", "--no-check", "-o", "", "src/files.ts"]);
 * cli(["-q", "--coverage", "-o", "", "src/files.ts"]);
 * // A Markdown file has no lines of its own to count:
 * cli(["-q", "--coverage", "-o", "", "example/math.md"]);
 * // Enough coverage, and too little:
 * cli(["-q", "--min-coverage", "50", "-o", "", "src/files.ts"]);
 * cli(["-q", "--min-coverage", "100", "-o", "", "src/coverage.ts"]);
 * // The diff from stdin:
 * cli(["-q", "--diff", "-", "-o", "", "src/files.ts"], "--- a/x\n+++ b/x\n");
 *
 * // An example fails: the failures come before the summary.
 * cli(["-q", "-o", "", "example/failing.ts"]);
 * // A path that cannot be read:
 * cli(["-o", "", "no/such/file.ts"]);
 * // Wrong arguments, a diff that cannot be read, and no usable tsc:
 * cli(["--unknown"]);
 * cli(["--diff", "no/such.diff", "src/files.ts"]);
 * cli(["-r", "node", "--tsc", "no/such/tsc", "-o", "", "src/files.ts"]);
 *
 * cli(["-h"]);
 * cli(["--help"], "", "node"); // Node.js runs it the same way.
 * ```
 *
 * @module
 */

import { Buffer } from "node:buffer";
import { realpathSync } from "node:fs";
import { readFile } from "node:fs/promises";
import process from "node:process";
import { pathToFileURL } from "node:url";
import {
  type CoverageStats,
  type Format,
  relative,
  resolvePath,
  type Runtime,
  testscript,
} from "./mod.ts";

const USAGE =
  `testscript - run the code blocks of your JSDoc and write the docs with the results

Usage:
  testscript [options] [paths...] [-- flags for each "deno run" / "node"]

Paths are files or directories (default: the current directory).

Options:
  -o, --output <file>   report to write (default: test.html or test.json)
  -f, --format <name>   html (docs with results) or json (results only)
                        (default: json if the output ends with .json)
  -r, --runtime <name>  deno or node (default: the runtime running testscript)
      --no-check        do not type check TypeScript examples
      --tsc <path>      tsc to type check with under node
                        (default: node_modules/.bin/tsc, then tsc on PATH)
  -j, --jobs <n>        examples to run at the same time
      --timeout <ms>    time limit of one example (default: 60000)
      --title <text>    title of the report
      --diff <file>     mark what a unified diff (git diff, diff -u, ...)
                        changes; - reads it from stdin
      --coverage        show which lines of the documented files the
                        examples ran
      --min-coverage <%>
                        fail when the examples ran less than this
                        percentage of the lines (implies --coverage)
  -q, --quiet           print only failures and the summary
  -h, --help            show this help

Examples:
  testscript src lib/util.ts       # one report for every file given
  testscript -o test.json src      # the results as JSON
  testscript src -- --allow-read   # examples may read files (deno)
  testscript --min-coverage 80 src # fail under 80% of the lines
  git diff main | testscript --diff - src   # mark the changes since main
`;

interface Args {
  paths: string[];
  output?: string;
  format?: Format;
  jobs?: number;
  timeoutMs?: number;
  title?: string;
  diff?: string;
  coverage?: boolean;
  minCoverage?: number;
  quiet: boolean;
  runtime?: Runtime;
  check: boolean;
  tsc?: string;
  runtimeFlags: string[];
  help: boolean;
}

/**
 * Parses the command line. Throws when an option is unknown or its value is
 * missing or invalid.
 *
 * ```test
 * ([]): { paths: [], quiet: false, check: true, runtimeFlags: [], help: false }
 * (["-q", "src", "--", "--allow-read"]): { paths: ["src"], quiet: true, check: true, runtimeFlags: ["--allow-read"], help: false }
 * ```
 *
 * @example Every option, by its short name and by its long one
 * ```test
 * (["-o", "out.json", "-f", "json", "-r", "node", "--no-check", "--tsc", "x/tsc", "-j", "4", "--timeout", "500", "--title", "T", "--diff", "pr.diff", "src", "lib/a.ts"]): { paths: ["src", "lib/a.ts"], output: "out.json", format: "json", runtime: "node", check: false, tsc: "x/tsc", jobs: 4, timeoutMs: 500, title: "T", diff: "pr.diff", quiet: false, runtimeFlags: [], help: false }
 * (["--output", "a.html", "--format", "html", "--runtime", "deno", "--jobs", "1", "--quiet", "--help"]): { paths: [], output: "a.html", format: "html", runtime: "deno", jobs: 1, quiet: true, check: true, runtimeFlags: [], help: true }
 * ```
 *
 * @example `--coverage` takes no value
 * ```test
 * (["--coverage", "src"]): { paths: ["src"], coverage: true, quiet: false, check: true, runtimeFlags: [], help: false }
 * ```
 *
 * @example `--min-coverage` takes a percentage and turns on `--coverage`
 * ```test
 * (["--min-coverage", "80", "src"]): { paths: ["src"], coverage: true, minCoverage: 80, quiet: false, check: true, runtimeFlags: [], help: false }
 * (["--min-coverage", "99.5"]): { paths: [], coverage: true, minCoverage: 99.5, quiet: false, check: true, runtimeFlags: [], help: false }
 * (["--min-coverage", "100"]): { paths: [], coverage: true, minCoverage: 100, quiet: false, check: true, runtimeFlags: [], help: false }
 * (["--min-coverage"]): throws
 * (["--min-coverage", "0"]): throws
 * (["--min-coverage", "101"]): throws
 * (["--min-coverage", "80%"]): throws
 * ```
 *
 * @example `--diff -` reads the diff from stdin
 * ```test
 * (["--diff", "-", "src"]): { paths: ["src"], diff: "-", quiet: false, check: true, runtimeFlags: [], help: false }
 * ```
 *
 * @example Everything after `--` goes to the runtime, options too
 * ```test
 * (["src", "--", "-q", "--allow-env"]): { paths: ["src"], quiet: false, check: true, runtimeFlags: ["-q", "--allow-env"], help: false }
 * ```
 *
 * @example A lone `-` is a path
 * ```test
 * (["-"]): { paths: ["-"], quiet: false, check: true, runtimeFlags: [], help: false }
 * ```
 *
 * @example An unknown option, a missing value and a wrong one
 * ```test
 * (["--unknown"]): throws
 * (["--output"]): throws
 * (["--diff"]): throws
 * (["--format", "xml"]): throws
 * (["--runtime", "bun"]): throws
 * ```
 *
 * @example `-j` takes a positive integer, `--timeout` a positive number
 * ```test
 * (["-j", "0"]): throws
 * (["-j", "1.5"]): throws
 * (["--timeout", "x"]): throws
 * (["--timeout", "-1"]): throws
 * (["--timeout", "0.5"]): { paths: [], timeoutMs: 0.5, quiet: false, check: true, runtimeFlags: [], help: false }
 * ```
 */
export function parseArgs(argv: string[]): Args {
  const args: Args = {
    paths: [],
    quiet: false,
    check: true,
    runtimeFlags: [],
    help: false,
  };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    const value = () => {
      const v = argv[++i];
      if (v === undefined) throw new Error(`${a} needs a value`);
      return v;
    };
    const number = () => {
      const n = Number(value());
      if (!Number.isFinite(n) || n <= 0) {
        throw new Error(`${a} needs a positive number`);
      }
      return n;
    };
    switch (a) {
      case "--":
        args.runtimeFlags = argv.slice(i + 1);
        return args;
      case "-o":
      case "--output":
        args.output = value();
        break;
      case "-j":
      case "--jobs":
        args.jobs = number();
        if (!Number.isInteger(args.jobs)) {
          throw new Error(`${a} needs a positive integer`);
        }
        break;
      case "-f":
      case "--format": {
        const v = value();
        if (v !== "html" && v !== "json") {
          throw new Error(`${a} must be html or json`);
        }
        args.format = v;
        break;
      }
      case "-r":
      case "--runtime": {
        const v = value();
        if (v !== "deno" && v !== "node") {
          throw new Error(`${a} must be deno or node`);
        }
        args.runtime = v;
        break;
      }
      case "--no-check":
        args.check = false;
        break;
      case "--tsc":
        args.tsc = value();
        break;
      case "--timeout":
        args.timeoutMs = number();
        break;
      case "--title":
        args.title = value();
        break;
      case "--diff":
        args.diff = value();
        break;
      case "--coverage":
        args.coverage = true;
        break;
      case "--min-coverage":
        args.minCoverage = number();
        if (args.minCoverage > 100) {
          throw new Error(`${a} needs a percentage up to 100`);
        }
        args.coverage = true;
        break;
      case "-q":
      case "--quiet":
        args.quiet = true;
        break;
      case "-h":
      case "--help":
        args.help = true;
        break;
      default:
        if (a.startsWith("-") && a !== "-") {
          throw new Error(`unknown option ${a}`);
        }
        args.paths.push(a);
    }
  }
  return args;
}

const tty = process.stdout.isTTY === true && !process.env.NO_COLOR;
const color = (code: number) => (s: string) =>
  tty ? `\x1b[${code}m${s}\x1b[0m` : s;
const green = color(32), red = color(31), dim = color(2), bold = color(1);

/** Reads a file, or stdin for `-`. */
async function readInput(path: string): Promise<string> {
  if (path !== "-") return await readFile(path, "utf8");
  const chunks: Buffer[] = [];
  for await (const chunk of process.stdin) chunks.push(Buffer.from(chunk));
  return Buffer.concat(chunks).toString("utf8");
}

async function run(args: Args) {
  const cwd = resolvePath("/", process.cwd());
  let diff: string | undefined;
  if (args.diff !== undefined) {
    try {
      diff = await readInput(args.diff);
    } catch (e) {
      throw new Error(
        `testscript: cannot read the diff ${args.diff}: ${
          (e as Error).message
        }`,
      );
    }
  }
  return await testscript({
    paths: args.paths,
    output: args.output,
    format: args.format,
    runtime: args.runtime,
    runtimeFlags: args.runtimeFlags,
    check: args.check,
    tsc: args.tsc,
    concurrency: args.jobs,
    timeoutMs: args.timeoutMs,
    title: args.title,
    diff,
    coverage: args.coverage,
    onResult: args.quiet ? undefined : (job, res) => {
      const where = relative(cwd, job.file);
      const mark = res.code === 0 ? green("ok  ") : red("FAIL");
      console.log(
        `${mark} ${where}:${job.line} ${
          dim(`(${job.kind}, ${res.durationMs.toFixed(0)} ms)`)
        }`,
      );
    },
  });
}

async function main(argv: string[]): Promise<number> {
  let args: Args;
  try {
    args = parseArgs(argv);
  } catch (e) {
    console.error(`testscript: ${(e as Error).message}\n\n${USAGE}`);
    return 2;
  }
  if (args.help) {
    console.log(USAGE);
    return 0;
  }

  let report;
  try {
    report = await run(args);
  } catch (e) {
    // Expected problems (e.g. no tsc) need no stack trace.
    if (!(e instanceof Error && e.message.startsWith("testscript:"))) throw e;
    console.error(e.message);
    return 2;
  }

  const { summary: s, failures } = report;
  if (failures.length > 0) {
    console.log(`\n${bold("failures:")}`);
    for (const f of failures) {
      const loc = f.line ? `${f.file}:${f.line}` : f.file; // already relative
      console.log(`  ${red("✕")} ${loc} ${dim(f.symbol)}\n      ${f.message}`);
    }
  }
  const c = report.coverage;
  const short = args.minCoverage !== undefined &&
    !(c && enoughCoverage(c, args.minCoverage));
  if (short) {
    console.log(
      `\n${red("✕")} ${
        bold("coverage")
      } is under --min-coverage ${args.minCoverage}%`,
    );
  }
  const coverage = !c
    ? ""
    : c.lines === 0
    ? " | coverage: no file ran"
    : ` | coverage: ${
      Math.floor(c.covered * 100 / c.lines)
    }% of lines (${c.covered}/${c.lines})`;
  const failed = s.failed > 0 || short;
  const verdict = failed ? red(bold("FAILED")) : green(bold("ok"));
  console.log(
    `\n${verdict} | ${s.passed} passed | ${s.failed} failed${
      s.ignored ? ` | ${s.ignored} ignored` : ""
    }${coverage} | ${report.files.length} file(s)`,
  );
  if (report.outputPath) console.log(`report: ${report.outputPath}`);
  return failed ? 1 : 0;
}

/**
 * Whether the examples ran at least `min` percent of the lines. The share is
 * not rounded, and with no line to count it is not enough.
 *
 * ```test
 * ({ lines: 10, covered: 8 }, 80): true
 * ({ lines: 10, covered: 7 }, 80): false
 * ({ lines: 1000, covered: 799 }, 80): false
 * ({ lines: 10000, covered: 7 }, 0.07): true
 * ({ lines: 3, covered: 2 }, 66.6): true
 * ({ lines: 3, covered: 3 }, 100): true
 * ({ lines: 0, covered: 0 }, 1): false
 * ```
 */
export function enoughCoverage(c: CoverageStats, min: number): boolean {
  // covered * 100 is exact, and the division rounds as parsing `min` does:
  // 7 of 10000 lines is 0.07%, even though 0.07 * 10000 is not 700.
  return c.lines > 0 && c.covered * 100 / c.lines >= min;
}

/** Whether this module is the program's entry point, under Deno or Node.js. */
function isMain(): boolean {
  const main = (import.meta as { main?: boolean }).main;
  if (typeof main === "boolean") return main;
  const entry = process.argv[1];
  if (!entry) return false;
  try {
    return import.meta.url === pathToFileURL(realpathSync(entry)).href;
  } catch {
    return false;
  }
}

if (isMain()) {
  process.exit(await main(process.argv.slice(2)));
}
