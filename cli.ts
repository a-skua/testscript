/**
 * Command line interface of testscript.
 *
 * ```sh
 * deno run -A jsr:@a-skua/testscript/cli [options] [paths...] [-- deno run flags]
 * ```
 *
 * @module
 */

import { relative, resolvePath, testscript } from "./mod.ts";

const USAGE =
  `testscript - run the code blocks of your JSDoc and write the docs with the results

Usage:
  testscript [options] [paths...] [-- flags for each "deno run"]

Paths are files or directories (default: the current directory).

Options:
  -o, --output <file>   report to write (default: test.html)
  -j, --jobs <n>        examples to run at the same time
      --timeout <ms>    time limit of one example (default: 60000)
      --title <text>    title of the report
  -q, --quiet           print only failures and the summary
  -h, --help            show this help

Example:
  testscript src -- --allow-read   # examples may read files
`;

interface Args {
  paths: string[];
  output: string;
  jobs?: number;
  timeoutMs?: number;
  title?: string;
  quiet: boolean;
  denoFlags: string[];
  help: boolean;
}

/** Parses the command line. */
export function parseArgs(argv: string[]): Args {
  const args: Args = {
    paths: [],
    output: "test.html",
    quiet: false,
    denoFlags: [],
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
        args.denoFlags = argv.slice(i + 1);
        return args;
      case "-o":
      case "--output":
        args.output = value();
        break;
      case "-j":
      case "--jobs":
        args.jobs = number();
        break;
      case "--timeout":
        args.timeoutMs = number();
        break;
      case "--title":
        args.title = value();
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

const tty = Deno.stdout.isTerminal() && !Deno.env.get("NO_COLOR");
const color = (code: number) => (s: string) =>
  tty ? `\x1b[${code}m${s}\x1b[0m` : s;
const green = color(32), red = color(31), dim = color(2), bold = color(1);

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

  const report = await testscript({
    paths: args.paths,
    output: args.output,
    denoFlags: args.denoFlags,
    concurrency: args.jobs,
    timeoutMs: args.timeoutMs,
    title: args.title,
    onResult: args.quiet ? undefined : (job, res) => {
      const where = relative(resolvePath("/", Deno.cwd()), job.file);
      const mark = res.code === 0 ? green("ok  ") : red("FAIL");
      console.log(
        `${mark} ${where}:${job.line} ${
          dim(`(${job.kind}, ${res.durationMs.toFixed(0)} ms)`)
        }`,
      );
    },
  });

  const { summary: s, failures } = report;
  if (failures.length > 0) {
    console.log(`\n${bold("failures:")}`);
    for (const f of failures) {
      const loc = f.line ? `${f.file}:${f.line}` : f.file; // already relative
      console.log(`  ${red("✕")} ${loc} ${dim(f.symbol)}\n      ${f.message}`);
    }
  }
  const cases = s.casesPassed + s.casesFailed > 0
    ? `; test cases: ${s.casesPassed} passed, ${s.casesFailed} failed`
    : "";
  const verdict = s.failed > 0 ? red(bold("FAILED")) : green(bold("ok"));
  console.log(
    `\n${verdict} | ${s.passed} passed | ${s.failed} failed${
      s.ignored ? ` | ${s.ignored} ignored` : ""
    }${cases} | ${report.files.length} file(s)`,
  );
  if (report.outputPath) console.log(`report: ${report.outputPath}`);
  return s.failed > 0 ? 1 : 0;
}

if (import.meta.main) {
  Deno.exit(await main(Deno.args));
}
