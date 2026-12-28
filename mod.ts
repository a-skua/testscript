/**
 * testscript runs the code blocks in your JSDoc comments as tests and writes
 * the documentation, together with every result, to a single HTML file
 * (or the results alone to a JSON file).
 *
 * It runs under Deno and Node.js, and can run the examples with either.
 *
 * This page and the one of
 * [`@askua/testscript/cli`](https://jsr.io/@askua/testscript/doc/cli) are the
 * specification of testscript: what they do not describe may change.
 *
 * ## Why
 *
 * testscript is made for reviewing changes, above all the many pull requests
 * that AI agents write. Reviewers no longer read all the code, but they still
 * read what an API is for and what its tests check. testscript puts both on
 * one page, and with {@linkcode Options.diff} (`--diff`) marks what a pull
 * request changes, so that a reviewer can answer three questions from the
 * report alone:
 *
 * 1. **Why is it needed?** The description says what problem the declaration
 *    solves.
 * 2. **What can be done with it?** `ts` examples show how to use it, with
 *    what they print.
 * 3. **Is it right?** `test` cases state what it returns for ordinary, edge
 *    and wrong inputs, each next to the actual result.
 *
 * The report answers only what the JSDoc says. On code without JSDoc it is
 * empty, and a few passing examples prove little. So "test it with
 * testscript" means "document it": see "Writing for review" below.
 *
 * ## Quick start
 *
 * Write examples in the JSDoc comment of an exported function, say `add` in
 * `add.ts`:
 *
 * ````md
 * Adds two numbers.
 *
 * ```test
 * (1, 2): 3
 * (3, 4): 7
 * ```
 *
 * @example
 * ```ts
 * console.log(add(1, 2)); // the output appears in the report
 * ```
 * ````
 *
 * Then run the command line interface. It writes `test.html` and exits with 1
 * if anything failed.
 *
 * ```sh
 * deno run -A jsr:@askua/testscript/cli add.ts
 * ```
 *
 * With Node.js, install the package and TypeScript 5.0 or later (used to type
 * check the examples), then run the installed file:
 *
 * ```sh
 * npx jsr add -D @askua/testscript
 * npm install -D typescript
 * node node_modules/@askua/testscript/cli.js add.ts
 * ```
 *
 * This needs Node.js 22.18+ or 23.6+. The documented files must be ES modules:
 * set `"type": "module"` in `package.json`, which `npm init` may have set to
 * `"commonjs"`. JSR cannot give npm packages a `bin`, so there is no
 * `testscript` command; a script in `package.json` helps:
 * `"testscript": "node node_modules/@askua/testscript/cli.js src"`.
 *
 * See [`@askua/testscript/cli`](https://jsr.io/@askua/testscript/doc/cli) for
 * the options and the files that are documented.
 *
 * ## Writing for review
 *
 * When you, or an AI agent, are asked to test code with testscript, write the
 * JSDoc that a reviewer needs to accept the change without reading the code:
 *
 * - **Every declaration that the change adds or changes has a JSDoc
 *   comment**, and every module a `@module` comment. testscript reports
 *   nothing about code without one.
 * - **The description says why**: the problem it solves, when to use it and
 *   when not, and how it differs from what already exists. It does not repeat
 *   the signature.
 * - **A `ts` example shows the intended use** and prints the results with
 *   `console.log`, so that the report shows them. Show how errors are handled
 *   too.
 * - **`test` cases are the specification**: the ordinary inputs, the edges
 *   (empty, zero, negative, the largest, Unicode, …) and the inputs that are
 *   rejected (`throws`). `@example` tags group them and say in their titles
 *   why they matter.
 * - **The examples cover the change.** A bug fix adds the case that failed
 *   before it. A new option has a case with it and one without it.
 * - **Related declarations are linked** with &#123;@link name}, so that a
 *   reviewer can follow them in the report.
 * - What a passing example cannot show, such as failures, side effects or
 *   speed, goes into the usual tests, and the description says so.
 *
 * For example:
 *
 * ````md
 * Parses a TCP port from configuration, such as an environment variable.
 * Unlike `Number`, it rejects what is not a port instead of returning `NaN`
 * or a fraction, so that a wrong setting fails at startup.
 *
 * @example Ordinary ports
 * ```test
 * ("80"): 80
 * ("8080"): 8080
 * ```
 *
 * @example The smallest and the largest
 * ```test
 * ("1"): 1
 * ("65535"): 65535
 * ```
 *
 * @example Not a port
 * ```test
 * ("0"): throws
 * ("65536"): throws
 * ("80.5"): throws
 * (""): throws
 * ```
 *
 * @example Fall back to a default
 * ```ts
 * let port = 8080;
 * try {
 *   port = parsePort("http");
 * } catch (e) {
 *   console.log((e as Error).message);
 * }
 * console.log(port);
 * ```
 * ````
 *
 * Then make the report of the change and read it as the reviewer will:
 *
 * ```sh
 * git diff origin/main | deno run -A jsr:@askua/testscript/cli --diff - src
 * ```
 *
 * Every declaration marked `changed` should have a description, examples and
 * cases, and nothing should fail. Link the report from the pull request, or
 * have CI upload it.
 *
 * To ask an agent for this, in `AGENTS.md` or `CLAUDE.md` for example:
 *
 * ```md
 * Test with testscript (https://jsr.io/@askua/testscript/doc): follow its
 * "Writing for review". Give every declaration you add or change a JSDoc
 * comment that says why it exists, shows its use in a `ts` example and
 * specifies it with `test` cases, edge and error cases included. Run it with
 * `--diff` against the base branch, and check that every changed declaration
 * is documented and passes.
 * ```
 *
 * ## What is documented
 *
 * All the files given go into one report. In each file (for Markdown, see
 * "Markdown files" below):
 *
 * - The JSDoc comment with `@module`, at the top, documents the module. It is
 *   shown as `(module)`.
 * - A JSDoc comment on a declaration documents it: a function, class, method,
 *   property, constructor, getter, setter, interface, type, enum, namespace
 *   or variable. They are named like `foo`, `Point`, `Point.origin` (static)
 *   and `Point#norm` (instance).
 * - The members of an interface, and of a type alias of an object type, are
 *   documented like those of a class, as `Options#check`. Those of types nested
 *   in them are only shown in the code, with their comments.
 *
 * ## Code blocks that run
 *
 * | Language                  | What runs                         | Passes when                            |
 * | ------------------------- | --------------------------------- | -------------------------------------- |
 * | `ts`, `typescript`, `tsx` | The block, after type checking it | It exits normally                      |
 * | `js`, `javascript`, `jsx` | The block                         | It exits normally                      |
 * | `test`                    | One call of a function per line   | Every result equals the expected value |
 *
 * - Each block is a program of its own and runs in a process of its own. The
 *   program is written next to the documented file, as a hidden
 *   `.testscript-…` file, so that relative imports work; it is removed
 *   afterwards.
 * - Add `ignore` after the language, as in `ts ignore`, to show a block
 *   without running it. Blocks in other languages are only shown.
 * - Stack traces and type errors point at the lines of the documented file,
 *   not of the program.
 *
 * ## `ts` and `js` blocks
 *
 * - They import the documented module's exports automatically, like
 *   `deno test --doc`. A name the block imports or declares itself wins.
 * - Type-only exports are imported with `import { type X }` in TypeScript,
 *   and not at all in JavaScript.
 * - The default export and names re-exported by `export * from` are not
 *   imported.
 * - What they print to stdout and stderr appears in the report.
 *
 * ## `test` blocks
 *
 * Each line is `(arguments): expected`, a call of the documented function.
 * Both sides are any expressions:
 *
 * ```test ignore
 * (1, 2): 3
 * ([1, 2]): { sum: 3 }
 * ("not a number"): throws
 * ```
 *
 * Write a name before the arguments to call an export of the file instead of
 * the documented function. This is how a `@module` comment, which documents no
 * function, shows what its module is for, with cases that run:
 *
 * ```test ignore
 * add(1, 2): 3
 * parse("1+2"): { op: "+", args: [1, 2] }
 * Point.origin(): { x: 0, y: 0 }
 * ```
 *
 * - A name is that of a named export, or a dotted path that starts with one,
 *   such as the static method `Point.origin`. It is not any other expression:
 *   use a `ts` block for those. The default export and names re-exported by
 *   `export * from` cannot be named.
 * - Named calls work in every JSDoc comment, and can be mixed with lines that
 *   start with `(`, which always call the documented function.
 * - A returned promise is awaited first.
 * - `throws` expects the call to throw or reject.
 * - Results are compared by structure, not by identity: the prototypes must
 *   be the same, and `Map`, `Set`, `Date`, `RegExp`, `URL`, `ArrayBuffer` and
 *   `NaN` are compared by content. Map keys and Set elements that are objects
 *   are compared by structure too. Private fields such as `#x` cannot be read
 *   from outside, so they are not compared.
 * - An object with a `toString` of its own, not a built-in one, such as an
 *   instance of a class that defines `toString`, is compared by what
 *   `toString` returns instead, and the report shows that as its result. This
 *   compares the objects that keep their content in private fields.
 * - The documented function, which lines that start with `(` call, must be an
 *   exported function, an exported variable holding a function, or a static
 *   method of an exported class. Anything else, such as an instance method or
 *   a function that is not exported, is an error: use a `ts` block for it.
 * - A line that is not a valid case fails the block, but the other cases
 *   still run.
 * - A test block has no comments: a line starting with `//` is not a valid
 *   case. Say why cases matter in the title of an `@example` tag instead, with
 *   a test block of its own under it, so that the report and JSR show it as
 *   a heading, as in the example of "Writing for review".
 * - A type error fails the block, but the cases still run, so that the report
 *   shows each result.
 * - Write each case on one line. The HTML report breaks long calls and
 *   expected values into lines at the elements of arrays and objects and at
 *   arguments.
 *
 * ## `pretest` blocks
 *
 * To use more than the module's exports in the cases, import or declare it in
 * a `ts` or `js` block marked `pretest`:
 *
 * ````md
 * ```ts pretest
 * import { ok } from "@askua/core/result";
 * ```
 *
 * ```test
 * ([]): ok({ debit: [], credit: [] })
 * ```
 * ````
 *
 * - It goes before the cases of every `test` block in the same comment, or in
 *   the whole file when it is in the `@module` comment, and runs once for each
 *   of those blocks. It does not change `ts` and `js` blocks.
 * - The `@module` comment's `pretest` blocks come first, then the
 *   declaration's, each in the order they are written, then the cases.
 * - In the cases, its names win over the module's exports. The calls are
 *   still of the documented function and the exports named, even if a
 *   `pretest` declares their names.
 * - Two `pretest` blocks that declare the same name are an error.
 * - Names it declares may go unused.
 * - It is always type checked as TypeScript, even when marked `js`. `tsx` and
 *   `jsx` blocks cannot be `pretest`.
 * - An error in it (a syntax error, a name declared twice, a type error or an
 *   exception) fails every `test` block that uses it, at the line of the
 *   `pretest`. With only type errors, the cases still run.
 * - A `pretest` that no `test` block uses is an error. A `test` block marked
 *   `ignore` counts as using it.
 * - Marked `ignore` too, it goes into no `test` block.
 * - The report shows it, but does not count it and the JSON report leaves it
 *   out, unless it fails or is ignored.
 *
 * ## Markdown files
 *
 * A Markdown file, such as a README, can be tested too, so that its examples
 * do not go out of date. Give it by name, as in `testscript src README.md`, or
 * give its directory. Mark a block that is not meant to run with `ignore`, as
 * in `ts ignore`.
 *
 * Its code blocks run like those of a JSDoc comment. It has no exports, so a
 * `pretest` block imports what the `test` blocks call:
 *
 * ````md
 * ```ts pretest
 * import { add } from "./add.ts";
 * ```
 *
 * ```test
 * add(1, 2): 3
 * ```
 * ````
 *
 * - Every case names what it calls: something that a `pretest` block of the
 *   file imports or declares, or a dotted path that starts with it.
 * - The `pretest` blocks go before the cases of every `test` block in the
 *   file, wherever they are.
 * - `ts` and `js` blocks import what they use themselves.
 * - Relative imports start from the directory of the file.
 * - Only what Markdown takes for a fenced code block runs, in lists and quotes
 *   too, but not in HTML comments or in indented code.
 * - JSDoc tags such as `@example` are only text. Put a heading above a `test`
 *   block to say why its cases matter.
 * - The report shows the file as one document. In the results it is called
 *   `(document)`.
 *
 * ## Checking a specification
 *
 * `test` blocks can check a design before there is any code: model it in a
 * `pretest` block, try every order of its events, and write the result as the
 * expected value. See
 * [MODEL_CHECKING.md](https://github.com/a-skua/testscript/blob/main/docs/MODEL_CHECKING.md)
 * for an example, and for what this cannot show.
 *
 * ## Type checking
 *
 * - The runtime's type checker checks TypeScript examples: Deno's own
 *   TypeScript, or under Node.js your `tsc`. Turn it off with
 *   {@linkcode Options.check} or `--no-check`.
 * - Every program is checked at once before any of them runs, so global
 *   declarations such as `declare global` in one example are seen by the
 *   others.
 * - A `ts` block with a type error does not run.
 *
 * ## Runtimes
 *
 * {@linkcode Options.runtime} (`--runtime`) chooses what runs the examples:
 * `deno` or `node`, by default the runtime running testscript. That one runs
 * them itself; the other one is the `deno` or `node` on the `PATH`.
 *
 * - The examples run in the working directory, with `NO_COLOR=1` and without
 *   `FORCE_COLOR`.
 * - {@linkcode Options.runtimeFlags}, or the arguments after `--` on the
 *   command line, go to each `deno run` or `node`.
 * - An example that takes longer than {@linkcode Options.timeoutMs} (60
 *   seconds by default) is killed with every process it started, and fails
 *   with the exit code 124.
 *
 * ### Deno
 *
 * - Examples run with `deno run --no-prompt` and without permissions. Grant
 *   them with the runtime flags, e.g. `--allow-read`.
 * - `deno check` gets the runtime flags too, but for the permission flags.
 *
 * ### Node.js
 *
 * - Examples are **not** sandboxed.
 * - TypeScript runs by type stripping, which needs Node.js 22.18+ or 23.6+.
 *   Syntax it cannot remove, such as `enum`, `namespace` and parameter
 *   properties, does not run, in the documented files either: pass
 *   `--experimental-transform-types` after `--`, or do without it.
 * - The programs are ES modules whatever `package.json` says, but the
 *   documented files must be ES modules too.
 * - `tsc` 5.0 or later type checks the examples: {@linkcode Options.tsc}
 *   (`--tsc`), otherwise the nearest `node_modules/.bin/tsc`, otherwise `tsc`
 *   on the `PATH`. Without one, testscript stops with an error, unless no
 *   example is TypeScript or type checking is off.
 * - The programs of each directory are checked with a temporary
 *   `tsconfig.json` that extends the nearest one. Without one, it is strict
 *   and uses `@types/node` if it is installed.
 * - `tsx` and `jsx` blocks do not run.
 * - Files whose names contain `#`, `?` or `%` need `--no-check`: `tsc` cannot
 *   resolve their imports.
 *
 * ## Server
 *
 * For examples that call an API, such as the requests in its documentation,
 * {@linkcode Options.server} starts a server before the examples run and stops
 * it afterwards. A `pretest` block is not the place for it: it runs once for
 * each `test` block, in processes of their own that would use the same port.
 *
 * ```ts ignore
 * import process from "node:process";
 * import { testscript } from "@askua/testscript";
 *
 * await testscript({
 *   paths: ["docs/api.md"],
 *   runtimeFlags: ["--allow-net=localhost:4000"],
 *   server: {
 *     command: "deno task dev",
 *     url: "http://localhost:4000/health",
 *     reuseExisting: !process.env.CI,
 *   },
 * });
 * ```
 *
 * - The server starts once, after type checking, however many blocks run. It
 *   does not start when no block runs, for example because of type errors.
 * - The examples start once {@linkcode ServerOptions.url} responds to a `GET`
 *   with a status below 500. Redirects are not followed.
 * - When the server exits before the examples have finished, or does not
 *   respond within {@linkcode ServerOptions.timeoutMs} (60 seconds by
 *   default), {@link testscript} rejects with the end of the server's output,
 *   and writes no report.
 * - A server that already responds at the URL is an error, as the examples
 *   might test an old version. With {@linkcode ServerOptions.reuseExisting}
 *   it is used, and not stopped afterwards.
 * - The server is stopped with every process it started, also when the run
 *   fails or is interrupted (Ctrl+C). It gets a SIGTERM, and is killed when
 *   it has not exited 5 seconds later.
 * - Examples run at the same time, so that those that change the same data
 *   need a {@linkcode Options.concurrency} of 1.
 * - There is no option for it on the command line.
 *
 * ## Links
 *
 * In the HTML report, the JSDoc tags &#123;@link name}, &#123;@linkcode name}
 * and &#123;@linkplain name} link to the declaration `name`:
 *
 * - &#123;@linkcode name} shows the name as code. &#123;@link name | text}
 *   and &#123;@link name text} show the text instead.
 * - A name is looked up in the same file first, then in the other files of
 *   the report in their order. `Point.norm` and `Point#norm` both find the
 *   method `norm`. A member without a JSDoc comment links to its owner.
 * - A URL that starts with `https://` or `http://` links to it.
 * - A name that is not in the report is shown without a link.
 * - A tag is on one line. In code spans and code blocks, it is only text.
 *
 * ## Reports
 *
 * {@linkcode Options.format} (`--format`) chooses one of two:
 *
 * - `html`, the default: the documentation, its Markdown rendered, with the
 *   results. Code, signatures and the tables of `test` blocks are
 *   highlighted. The report has no JavaScript.
 * - `json`: the results only, for CI, other tools and AI agents. It is the
 *   default when the output ends with `.json`.
 *
 * Both are made from the same results, so they agree on what passed. The JSON
 * looks like this:
 *
 * ```jsonc
 * {
 *   "version": 2, // goes up only when the shape changes incompatibly
 *   "meta": {
 *     "title": "…",
 *     "testscriptVersion": "0.5.0", // the testscript that made the report
 *     "root": "/abs/path",
 *     "generatedAt": "2026-12-11T00:00:00.000Z",
 *     "runtime": "Deno 2.8.2 · TypeScript 6.0.3"
 *   },
 *   "status": "fail", // "pass", "fail", or "" when nothing ran
 *   "summary": {
 *     "passed": 27, // tests: each ts or js block, and each line of a test block
 *     "failed": 8,
 *     "ignored": 1, // blocks
 *     "casesPassed": 22, // lines of test blocks whose block ran, by their own result
 *     "casesFailed": 5
 *   },
 *   "files": [{
 *     "path": "example/failing.ts", // relative to root
 *     "status": "fail",
 *     // The blocks that run: ts, js and test, with "ignored" for ignored ones
 *     "blocks": [{
 *       "symbol": "double", // "(module)" for the @module comment, "(document)" for Markdown
 *       "line": 17, // the block's first line, from 1
 *       "lang": "test",
 *       "info": "test",
 *       "code": "(1): 2\n(3): 6\n(4): 8",
 *       "status": "fail",
 *       "durationMs": 230.5,
 *       "stdout": "…",
 *       "stderr": "…",
 *       "error": "…", // only when there is one
 *       "cases": [{
 *         "line": 18,
 *         "call": "double(3)",
 *         "expected": "6",
 *         "actual": "7",
 *         "status": "fail"
 *       }],
 *       "caseErrors": [{
 *         "line": 36,
 *         "source": "(\"7\" 42",
 *         "message": "unbalanced parentheses"
 *       }]
 *     }]
 *   }],
 *   "failures": [{
 *     "file": "example/failing.ts",
 *     "line": 17,
 *     "symbol": "double",
 *     "message": "double(3): expected 6, got 7"
 *   }]
 * }
 * ```
 *
 * In the HTML report, a `@module` comment whose `test` blocks run is titled
 * "Module usage" and listed with the declarations.
 *
 * The summary and the labels of the files, the declarations and the module
 * comments in the HTML report count tests, such as `3 passed`, or `1 failed`
 * and `2 passed`. A `ts` or `js` block is one test, and each line of a `test`
 * block is one, so a `test` block of three lines that pass counts as
 * `3 passed`; so does its own label.
 *
 * - A line of a `test` block that could not be parsed has failed.
 * - Every line of a `test` block that could not run has failed: one whose
 *   function cannot be found, or that ended before reporting its results.
 * - A `test` block that failed although every line passed, for example on a
 *   type error, is one failed test, and its label shows only `failed`.
 * - An ignored block is one, whatever it holds.
 *
 * The index of the HTML report lists the declarations of each file and, under
 * each, the titles of its `@example` tags with the status of their examples,
 * so that it shows what is tested. An `@example` without a title is not
 * listed. For a Markdown file, it lists the headings of levels 1 and 2, except
 * those in lists and quotes, with the status of the examples in their sections.
 *
 * The HTML report can be read a part at a time: the filters in the summary
 * show only the declarations and module comments with a label, and the files
 * that have any.
 *
 * - `failed`, `passed` and `ignored` are the status of the examples: a
 *   declaration has failed if any of them fails, else passed if any passes,
 *   else is ignored if any is ignored. `failed` also shows the files that
 *   could not be read or parsed.
 * - `changed` shows what a diff changes (see "Changes" below).
 * - A filter is there only when it has something to show, and `all` shows
 *   everything again.
 *
 * ## Changes
 *
 * Given a unified diff ({@linkcode Options.diff}, `--diff`), the report
 * marks what it changes, for example what a pull request changes:
 *
 * ```sh
 * git diff origin/main | deno run -A jsr:@askua/testscript/cli --diff - src
 * ```
 *
 * - Any unified diff works: `git diff`, `diff -u`, `hg diff` and so on.
 *   testscript runs no version control itself.
 * - Only the lines of the new version count: those added or changed, and
 *   where lines were removed.
 * - The paths in the diff are relative to wherever it was made, so a path
 *   matches the end of a documented file's path. When it matches no file
 *   as a whole, it is tried without its first component, such as the `a/`
 *   and `b/` of git. The longest match wins.
 * - The HTML report marks the changed files, declarations, text (the text
 *   of tags such as `@param` too), code blocks and their changed lines, and
 *   `test` cases, and counts the changed declarations and module comments.
 *   A declaration changes when anything from its JSDoc comment to its end
 *   does.
 * - The JSON report adds `"changed": true` to the changed files, blocks and
 *   cases.
 * - The diff changes only what is marked: every example still runs.
 *
 * ## Coverage
 *
 * With {@linkcode Options.coverage} (`--coverage`), the report also shows how
 * much of the code of the documented files the examples ran, so that a
 * reviewer sees what no example tries:
 *
 * ```sh
 * deno run -A jsr:@askua/testscript/cli --coverage src
 * ```
 *
 * - It counts lines. A line with code has run when an example ran it at least
 *   once. Lines with only types, comments or nothing do not count.
 * - The HTML report shows the share of the lines that ran for all the files,
 *   for each file and for each declaration, from its first line to its last,
 *   and lists the lines of a declaration that no example ran.
 * - The JSON report adds `"coverage": { "lines": 6, "covered": 5 }` to the
 *   report and to each file; that of a file also has the lines that did not
 *   run, as `"notRun": [10]`. {@linkcode Report.coverage} has the numbers of
 *   the whole report.
 * - Only the documented files count, and only those that an example loaded:
 *   a file that no example imports has no coverage. Markdown files have none.
 * - Under Deno, each example records what it ran in `DENO_COVERAGE_DIR`, and
 *   `deno coverage` counts the lines.
 * - Under Node.js, each example records V8's ranges in `NODE_V8_COVERAGE`. A
 *   line has code when a statement starts on it, and it ran as often as the
 *   statement on it that ran most. The line of a function's declaration,
 *   `const f = () => …` too, runs when the function is called, and that of a
 *   class field when an instance is made. The ranges are those of the file after
 *   Node.js removed its types, so with `--experimental-transform-types`
 *   lines after code that it transforms, such as an `enum`, may be wrong.
 * - The two runtimes count the lines a little differently: Deno also counts,
 *   for example, the lines that close blocks.
 * - On the command line, `--min-coverage <percent>` fails the run when the
 *   examples ran less than that share of the lines of all the files. A
 *   script compares {@linkcode Report.coverage} itself.
 *
 * ## Use as a library
 *
 * Add the package with `deno add jsr:@askua/testscript` or
 * `npx jsr add @askua/testscript`.
 *
 * ```ts
 * import { testscript } from "@askua/testscript";
 *
 * const { summary, failures } = await testscript({
 *   paths: ["src"],
 *   output: "test.html",
 * });
 * for (const f of failures) console.error(`${f.file}:${f.line} ${f.message}`);
 * console.log(summary.failed === 0 ? "ok" : "failed");
 * ```
 *
 * ### Options
 *
 * Every option of {@link testscript}, with the one of the command line that
 * does the same:
 *
 * | Option                              | Command line     | Default                        |
 * | ----------------------------------- | ---------------- | ------------------------------ |
 * | **What to test**                    |                  |                                |
 * | {@linkcode Options.paths}           | `[paths...]`     | The current directory          |
 * | {@linkcode Options.cwd}             |                  | The current directory          |
 * | **How to run it**                   |                  |                                |
 * | {@linkcode Options.runtime}         | `--runtime`      | What runs testscript           |
 * | {@linkcode Options.runtimeFlags}    | After `--`       | None                           |
 * | {@linkcode Options.check}           | `--no-check`     | `true`                         |
 * | {@linkcode Options.tsc}             | `--tsc`          | The nearest one                |
 * | {@linkcode Options.concurrency}     | `--jobs`         | The number of CPUs, up to 8    |
 * | {@linkcode Options.timeoutMs}       | `--timeout`      | 60 000 (one minute)            |
 * | {@linkcode Options.server}          |                  | None                           |
 * | **The report**                      |                  |                                |
 * | {@linkcode Options.output}          | `--output`       | `test.html` or `test.json`     |
 * | {@linkcode Options.format}          | `--format`       | By the extension of the output |
 * | {@linkcode Options.title}           | `--title`        | The name of the directory      |
 * | {@linkcode Options.diff}            | `--diff`         | None                           |
 * | {@linkcode Options.coverage}        | `--coverage`     | `false`                        |
 * | {@linkcode Options.onResult}        |                  | None                           |
 *
 * `--diff` takes the path of a file, but {@linkcode Options.diff} its text. A
 * script reads the changes of a branch like this:
 *
 * ```ts ignore
 * import { execFileSync } from "node:child_process";
 * import { testscript } from "@askua/testscript";
 *
 * await testscript({
 *   paths: ["src"],
 *   diff: execFileSync("git", ["diff", "origin/main"], { encoding: "utf8" }),
 *   onResult: (job, result) =>
 *     console.log(result.code === 0 ? "ok" : "FAIL", `${job.file}:${job.line}`),
 * });
 * ```
 *
 * ## Limitations
 *
 * - Each block starts a process, which takes time when there are many.
 * - Windows paths are not tested, and on Windows only the shell that runs the
 *   command of a server is stopped, not what it started.
 *
 * @module
 */

import { readdir, readFile, stat, writeFile } from "node:fs/promises";
import { availableParallelism } from "node:os";
import process from "node:process";
import {
  createRunner,
  forEachConcurrently,
  hostRuntime,
  mayRun,
  type Program,
  removeFiles,
  resolvePath,
  type Runner,
  type Runtime,
  writeHarness,
  writeProgram,
} from "./src/run.ts";
import { type Server, type ServerOptions, startServer } from "./src/server.ts";
import { startCoverage } from "./src/coverage.ts";
import { isSkippedDir, isSource, reportFormat } from "./src/files.ts";
import { relative, tidyOutput } from "./src/output.ts";
import { version } from "./lib/version.ts";
import {
  type CoverageInput,
  type CoverageStats,
  type Failure,
  type Format,
  type Job,
  type JobResult,
  loadCore,
  type Summary,
} from "./src/wasm.ts";

export { relative, resolvePath };
export type {
  CoverageStats,
  Failure,
  Format,
  Job,
  JobResult,
  Runtime,
  ServerOptions,
  Summary,
};

/**
 * Options of {@link testscript}. All of them are optional: without any, it
 * tests the current directory and writes `test.html`.
 *
 * "Options" in the documentation of the module lists them by purpose, with
 * the command line option for each.
 */
export interface Options {
  /**
   * Files or directories to document, relative to {@linkcode Options.cwd}.
   * Defaults to that directory, also when the array is empty.
   *
   * A file is documented whatever its name. A directory is searched for
   * TypeScript, JavaScript and Markdown files, but for tests, `*.d.ts`, hidden
   * files and `node_modules`. The report has the files in the order of the
   * paths; one that two paths lead to is in it twice. A path that does not
   * exist rejects.
   *
   * For example: `["src", "README.md"]`.
   */
  paths?: string[];
  /**
   * The file to write the report to, relative to {@linkcode Options.cwd}. Its
   * directory must exist, and a file that is there is overwritten.
   *
   * Defaults to `test.html`, or `test.json` when {@linkcode Options.format} is
   * `json`. With an empty string no file is written: read
   * {@linkcode Report.content} instead.
   */
  output?: string;
  /**
   * What the report has in it:
   *
   * - `html`: the documentation with the results, to read.
   * - `json`: the results only, for CI, other tools and AI agents. See
   *   "Reports" above for its shape.
   *
   * Defaults to `json` when {@linkcode Options.output} ends with `.json`,
   * otherwise `html`.
   */
  format?: Format;
  /**
   * The directory to work in, relative to the current one, which is the
   * default. {@linkcode Options.paths}, {@linkcode Options.output} and
   * {@linkcode Options.tsc} are relative to it, the examples and the server
   * run in it, and the report shows paths relative to it.
   *
   * Set it to `import.meta.dirname` in a script that should do the same
   * wherever it is started from.
   */
  cwd?: string;
  /**
   * What runs the examples, whichever runs testscript itself, which is the
   * default:
   *
   * - `deno`: `deno run`, without permissions unless
   *   {@linkcode Options.runtimeFlags} grants them. Deno checks the types.
   * - `node`: `node`, which removes the types, and is **not** sandboxed. `tsc`
   *   checks the types.
   *
   * The one that does not run testscript must be on the `PATH`. See "Runtimes"
   * above for what each of them needs.
   */
  runtime?: Runtime;
  /**
   * Flags for each `deno run` or `node` that runs an example. None by default.
   *
   * With Deno, this is how examples get permissions, for example
   * `["--allow-read=data", "--allow-net=localhost:4000"]`. Each flag is an
   * element of its own. They do not apply to {@linkcode Options.server}, whose
   * command has flags of its own.
   */
  runtimeFlags?: string[];
  /**
   * Whether to type check the TypeScript examples. Defaults to `true`: a `ts`
   * block with a type error does not run and fails, and a `test` block with
   * one fails, but shows the result of each case.
   *
   * With `false`, type errors are not found, and Node.js needs no `tsc`.
   */
  check?: boolean;
  /**
   * The `tsc` that checks the types when {@linkcode Options.runtime} is `node`,
   * 5.0 or later. Not used with Deno.
   *
   * A path with a slash is relative to {@linkcode Options.cwd}; a name alone is
   * looked up on the `PATH`. Defaults to the nearest `node_modules/.bin/tsc`,
   * then `tsc` on the `PATH`.
   */
  tsc?: string;
  /**
   * How many examples run at the same time: a positive integer. Defaults to
   * the number of CPUs available, up to 8.
   *
   * Set it to 1 when examples change something they share, such as a file or
   * the data of a server.
   */
  concurrency?: number;
  /**
   * Time limit of one example in milliseconds. Defaults to 60 000.
   *
   * An example that takes longer is killed with every process it started, and
   * fails with the exit code 124; the others still run. The time the server
   * takes to start has a limit of its own, {@linkcode ServerOptions.timeoutMs}.
   */
  timeoutMs?: number;
  /**
   * A server to start before the examples run and to stop afterwards, for
   * examples that call an API. None by default. See "Server" above.
   */
  server?: ServerOptions;
  /**
   * Title of the report. Defaults to the name of the directory
   * {@linkcode Options.cwd}, such as `my-project`. The report shows the
   * version of testscript apart from the title, so it stays with a title of
   * one's own.
   */
  title?: string;
  /**
   * The text of a unified diff, such as the output of `git diff` or `diff -u`,
   * not the path of a file. The report marks what it changes; every example
   * still runs. Nothing is marked by default. See "Changes" above.
   */
  diff?: string;
  /**
   * Whether to measure which lines of the documented files the examples run,
   * and show the share in the report. Defaults to `false`. See "Coverage"
   * above.
   */
  coverage?: boolean;
  /**
   * Called after each example has finished, for example to show the progress.
   * Not called for blocks that are ignored or cannot run.
   *
   * Examples run at the same time, so the calls come in the order they finish.
   * A {@linkcode JobResult.code} of 0 means that the example passed. When it
   * throws, no more examples start and {@link testscript} rejects. A promise
   * it returns is not awaited.
   */
  onResult?: (job: Job, result: JobResult) => void;
}

/** What {@link testscript} returns. */
export interface Report {
  /** How many tests passed and failed. */
  summary: Summary;
  /** What failed, empty if everything passed. */
  failures: Failure[];
  /** The report's format. */
  format: Format;
  /** The report, as HTML or JSON. */
  content: string;
  /** The absolute path the report was written to, if any. */
  outputPath?: string;
  /** The documented files. */
  files: string[];
  /**
   * How many lines of code the documented files have, and how many of them
   * the examples ran, when {@linkcode Options.coverage} is set.
   */
  coverage?: CoverageStats;
}

async function collect(path: string, out: string[], explicit: boolean) {
  const st = await stat(path);
  if (st.isFile()) {
    if (explicit || isSource(basename(path))) out.push(path);
    return;
  }
  if (!st.isDirectory()) return;
  const entries: string[] = [];
  for (const e of await readdir(path, { withFileTypes: true })) {
    if (e.isDirectory() ? isSkippedDir(e.name) : e.name.startsWith(".")) {
      continue;
    }
    entries.push(e.name);
  }
  entries.sort();
  for (const name of entries) await collect(`${path}/${name}`, out, false);
}

function basename(p: string): string {
  return p.slice(p.lastIndexOf("/") + 1);
}

/**
 * Documents and tests the given files, then writes the report.
 *
 * Failing examples do not reject the promise: look at `summary.failed` or
 * `failures`. It rejects when the run itself is impossible, e.g. when a path
 * does not exist, there is no `tsc` to type check with under Node.js or the
 * server does not start.
 *
 * @example Write an HTML report
 * ```ts
 * import { testscript } from "@askua/testscript";
 *
 * const report = await testscript({ paths: ["src"] });
 * console.log(report.outputPath, report.summary);
 * ```
 *
 * @example Get the results as JSON without writing a file
 * ```ts
 * import { testscript } from "@askua/testscript";
 *
 * const { content } = await testscript({
 *   paths: ["src"],
 *   format: "json",
 *   output: "",
 * });
 * console.log(JSON.parse(content).status);
 * ```
 *
 * @example Let the examples read files (Deno)
 * ```ts
 * import { testscript } from "@askua/testscript";
 *
 * await testscript({ paths: ["src"], runtimeFlags: ["--allow-read"] });
 * ```
 *
 * @example Count the lines that the examples run
 * ```ts
 * import { testscript } from "@askua/testscript";
 *
 * const { coverage } = await testscript({
 *   paths: ["example/math.ts"],
 *   output: "",
 *   coverage: true,
 * });
 * console.log(coverage);
 * ```
 *
 * @example Run the examples with Node.js
 * ```ts
 * import { testscript } from "@askua/testscript";
 *
 * const { summary, coverage } = await testscript({
 *   paths: ["example/math.ts"],
 *   output: "",
 *   runtime: "node",
 *   coverage: true,
 * });
 * console.log(summary.passed, coverage);
 * ```
 *
 * @example Failing examples do not reject
 * ```ts
 * import { testscript } from "@askua/testscript";
 *
 * const { summary, failures } = await testscript({
 *   paths: ["example/failing.ts"],
 *   output: "",
 * });
 * console.log(summary.failed, failures[0]);
 * ```
 *
 * @example An example that runs too long fails with the exit code 124
 * ```ts
 * import { mkdtemp, rm, writeFile } from "node:fs/promises";
 * import { tmpdir } from "node:os";
 * import { testscript } from "@askua/testscript";
 *
 * const dir = await mkdtemp(`${tmpdir()}/testscript-`);
 * const fence = "`".repeat(3);
 * await writeFile(
 *   `${dir}/slow.md`,
 *   `${fence}ts\nawait new Promise((r) => setTimeout(r, 10_000));\n${fence}\n`,
 * );
 * const { failures } = await testscript({
 *   paths: [dir],
 *   output: "",
 *   timeoutMs: 500,
 * });
 * console.log(failures[0].message);
 * await rm(dir, { recursive: true });
 * ```
 *
 * @example A path that is neither a file nor a directory is left out
 * ```ts
 * import { testscript } from "@askua/testscript";
 *
 * const { files } = await testscript({ paths: ["/dev/null"], output: "" });
 * console.log(files);
 * ```
 *
 * @example It rejects when the run is impossible
 * ```ts
 * import { type Options, testscript } from "@askua/testscript";
 *
 * const impossible: Options[] = [
 *   { paths: ["no/such/file.ts"] },
 *   { concurrency: 0 },
 *   { runtime: "node", tsc: "no/such/tsc" },
 * ];
 * for (const options of impossible) {
 *   try {
 *     await testscript({ paths: ["src/files.ts"], output: "", ...options });
 *   } catch (e) {
 *     console.log((e as Error).message);
 *   }
 * }
 * ```
 *
 * @param options What to document and how to run it.
 * @returns The outcome and the report.
 */
export async function testscript(options: Options = {}): Promise<Report> {
  const concurrency = options.concurrency ??
    Math.max(1, Math.min(8, availableParallelism()));
  if (!Number.isInteger(concurrency) || concurrency < 1) {
    throw new Error("testscript: concurrency must be a positive integer");
  }
  const cwd = resolvePath(process.cwd(), options.cwd ?? ".");
  const format = options.format ?? reportFormat(options.output);
  const output = options.output ?? `test.${format}`;
  const files: string[] = [];
  for (const p of options.paths?.length ? options.paths : ["."]) {
    await collect(resolvePath(cwd, p), files, true);
  }
  const outputPath = output ? resolvePath(cwd, output) : undefined;

  const core = await loadCore();
  const inputs = await Promise.all(
    files.map(async (path) => ({ path, text: await readFile(path, "utf8") })),
  );
  const { json, plan } = core.plan(inputs);

  const timeoutMs = options.timeoutMs ?? 60_000;
  const runtime = options.runtime ?? hostRuntime();
  const coverage = options.coverage
    ? await startCoverage(runtime, cwd)
    : undefined;
  let runner: Runner;
  let results: JobResult[];
  let measured: CoverageInput | undefined;
  try {
    runner = await createRunner({
      runtime,
      check: options.check ?? true,
      flags: options.runtimeFlags ?? [],
      cwd,
      timeoutMs,
      tsc: options.tsc,
      env: coverage?.env,
    }, plan.jobs.some((j) => j.ext === ".ts" || j.ext === ".tsx"));
    results = await runJobs(plan.jobs, plan.harness, {
      cwd,
      runner,
      concurrency,
      timeoutMs,
      server: options.server,
      onResult: options.onResult,
    });
    measured = await coverage?.collect(inputs);
  } finally {
    await coverage?.dispose();
  }

  const out = core.render(json, results, {
    title: options.title ?? (basename(cwd) || "testscript"),
    testscriptVersion: version,
    root: cwd,
    generatedAt: new Date().toISOString(),
    runtime: runner.description,
  }, { format, diff: options.diff, coverage: measured });
  if (outputPath) await writeFile(outputPath, out.content);
  return {
    summary: out.summary,
    failures: out.failures ?? [],
    format,
    content: out.content,
    outputPath,
    files,
    ...out.coverage && {
      coverage: { lines: out.coverage.lines, covered: out.coverage.covered },
    },
  };
}

interface RunOptions {
  cwd: string;
  runner: Runner;
  concurrency: number;
  timeoutMs: number;
  server?: ServerOptions;
  onResult?: (job: Job, result: JobResult) => void;
}

async function runJobs(
  jobs: Job[],
  harness: string,
  opts: RunOptions,
): Promise<JobResult[]> {
  const results: JobResult[] = new Array(jobs.length);
  const temporary: string[] = [];
  let server: Server | undefined;
  try {
    const harnesses = await writeHarness(opts.runner, jobs, harness, temporary);
    const written = await Promise.allSettled(
      jobs.map((job) => writeProgram(opts.runner, job, harnesses.get(job.dir))),
    );
    const programs = written.flatMap((w) =>
      w.status === "fulfilled" ? [w.value] : []
    );
    temporary.push(...programs.map((p) => p.file));
    for (const w of written) if (w.status === "rejected") throw w.reason;
    // Type check every program at once, then run them without checking.
    const typeErrors = await opts.runner.check(programs, opts.concurrency);
    // After every file is written, which a server may watch.
    const runs = programs.some((p) => mayRun(p.job, typeErrors.get(p.file)));
    if (opts.server && runs) {
      server = await startServer(opts.server, opts.cwd);
    }
    await forEachConcurrently(programs, opts.concurrency, async (p, i) => {
      server?.assertRunning();
      results[i] = await runJob(p, typeErrors.get(p.file), opts);
      opts.onResult?.(p.job, results[i]);
    });
    server?.assertRunning();
  } finally {
    await server?.stop();
    await removeFiles(temporary);
  }
  return results;
}

async function runJob(
  { job, file }: Program,
  typeErrors: string | undefined,
  opts: RunOptions,
): Promise<JobResult> {
  const start = performance.now();
  const r = await opts.runner.run(job, file, typeErrors);
  const tidy = (s: string) => tidyOutput(s, file, job, opts.cwd);
  let stderr = tidy(r.stderr);
  if (r.timedOut) stderr += `\ntimed out after ${opts.timeoutMs} ms`;
  return {
    id: job.id,
    code: r.timedOut ? 124 : r.code,
    stdout: tidy(r.stdout),
    stderr,
    durationMs: performance.now() - start,
  };
}
