/**
 * Examples that fail on purpose, to show how failures look in the report.
 *
 * `deno task test:failing` documents this file and writes
 * `test-failing.html`; it exits with 1. Every other example lives in
 * `math.ts`, which passes.
 *
 * @module
 */

/**
 * Doubles `n`, except that it gets 3 wrong.
 *
 * A `test` block runs every case; only the wrong one fails:
 *
 * ```test
 * (1): 2
 * (3): 6
 * (4): 8
 * ```
 */
export function double(n: number): number {
  return n === 3 ? 7 : n * 2;
}

/**
 * Parses a positive integer.
 *
 * ```test
 * ("42"): 42
 * ```
 *
 * @example Throws, but a number is expected
 * ```test
 * ("-1"): -1
 * ```
 *
 * @example Returns, but an error is expected
 * ```test
 * ("1.5"): throws
 * ```
 *
 * @example A line that is not a case fails the block, but the other cases still run
 * ```test
 * ("7"): 7
 * ("7" 42
 * ```
 *
 * @example A comment is not a case either: it goes in the title of an `@example`, as here
 * ```test
 * // why this case matters
 * ("8"): 8
 * ```
 */
export function parsePositive(s: string): number {
  const n = Number.parseFloat(s);
  if (!(n > 0)) throw new RangeError(`not positive: ${s}`);
  return n;
}

/**
 * Resolves to the user's name.
 *
 * A rejected promise fails like a thrown error:
 *
 * ```test
 * (1): "alice"
 * (2): "bob"
 * ```
 *
 * A type error fails a `test` block too, but its cases still run:
 *
 * ```test
 * ("1"): "alice"
 * ```
 */
export async function userName(id: number): Promise<string> {
  await Promise.resolve();
  const names: Record<number, string> = { 1: "alice" };
  if (!(id in names)) throw new Error(`no user ${id}`);
  return names[id];
}

/**
 * Formats a price in yen.
 *
 * A type error: the block does not run.
 *
 * ```ts
 * const label: number = yen(1200);
 * console.log(label);
 * ```
 *
 * An uncaught error, after some output:
 *
 * ```ts
 * console.log(yen(1200));
 * throw new Error("the stack trace points at this line");
 * ```
 *
 * JavaScript fails the same way:
 *
 * ```js
 * if (yen(5) !== "¥5") throw new Error(`unexpected: ${yen(5)}`);
 * ```
 */
export function yen(n: number): string {
  return `¥${n.toLocaleString("en-US")}.00`;
}
