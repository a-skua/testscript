/**
 * A tiny math library documented with testscript.
 *
 * Every `ts`, `js` and `test` code block below runs when you run testscript,
 * and the results show up next to them in `test.html`.
 *
 * A module has no function of its own to call, so the cases here name one:
 *
 * ```test
 * add(1, 2): 3
 * factorize(12): [2, 2, 3]
 * Vec.add(new Vec(1, 2), Vec.zero()): new Vec(1, 2)
 * divide(1, 0): throws
 * ```
 *
 * @module
 */

/**
 * Adds two numbers.
 *
 * ```test
 * (1, 2): 3
 * (3, 4): 7
 * (-1, 1): 0
 * (0.1, 0.2): 0.30000000000000004
 * ```
 *
 * @param a - the left operand
 * @param b - the right operand
 * @returns the sum of `a` and `b`
 */
export function add(a: number, b: number): number {
  return a + b;
}

/**
 * Divides `a` by `b`, refusing to divide by zero.
 *
 * ```test
 * (6, 3): 2
 * (1, 4): 0.25
 * ```
 *
 * @example Dividing by zero throws a RangeError
 * ```test
 * (1, 0): throws
 * ```
 *
 * @example Handling the error
 * ```ts
 * try {
 *   divide(1, 0);
 * } catch (e) {
 *   console.log((e as Error).message);
 * }
 * ```
 *
 * @throws {RangeError} when `b` is zero
 */
export function divide(a: number, b: number): number {
  if (b === 0) throw new RangeError("division by zero");
  return a / b;
}

/**
 * Splits `n` into its prime factors, smallest first.
 *
 * ```test
 * (12): [2, 2, 3]
 * (17): [17]
 * (1): []
 * ```
 */
export const factorize = (n: number): number[] => {
  const out: number[] = [];
  for (let p = 2; p * p <= n; p++) {
    while (n % p === 0) {
      out.push(p);
      n /= p;
    }
  }
  if (n > 1) out.push(n);
  return out;
};

/**
 * Resolves to the mean of the numbers after a short delay, like an API call
 * would. Promises are awaited before comparing.
 *
 * ```test
 * ([1, 2, 3]): 2
 * ([]): NaN
 * ```
 */
export async function mean(xs: number[]): Promise<number> {
  await new Promise((resolve) => setTimeout(resolve, 1));
  return xs.reduce((a, b) => a + b, 0) / xs.length;
}

/**
 * A two-dimensional vector.
 *
 * @example
 * ```ts
 * const v = new Vec(3, 4);
 * console.log(v.length());
 * console.log(Vec.add(v, Vec.zero()));
 * ```
 *
 * It works from JavaScript too:
 *
 * ```js
 * const v = new Vec(1, 1);
 * if (v.length() !== Math.SQRT2) throw new Error("unexpected length");
 * console.log("ok:", v.length());
 * ```
 */
export class Vec {
  readonly x: number;
  readonly y: number;

  constructor(x: number, y: number) {
    this.x = x;
    this.y = y;
  }

  /**
   * The zero vector.
   *
   * ```test
   * (): new Vec(0, 0)
   * ```
   */
  static zero(): Vec {
    return new Vec(0, 0);
  }

  /**
   * Adds two vectors.
   *
   * ```test
   * (new Vec(1, 2), new Vec(3, 4)): new Vec(4, 6)
   * ```
   */
  static add(a: Vec, b: Vec): Vec {
    return new Vec(a.x + b.x, a.y + b.y);
  }

  /** The Euclidean length. */
  length(): number {
    return Math.hypot(this.x, this.y);
  }
}

/**
 * A fraction in lowest terms. Its numerator and denominator are private, so
 * the cases compare fractions, and the report shows them, by `toString`.
 */
export class Fraction {
  #n: number;
  #d: number;

  private constructor(n: number, d: number) {
    this.#n = n;
    this.#d = d;
  }

  /**
   * Makes the fraction `n/d`, reduced.
   *
   * ```test
   * (2, 4): Fraction.of(1, 2)
   * (3, -6): Fraction.of(-1, 2)
   * (1, 0): throws
   * ```
   */
  static of(n: number, d: number): Fraction {
    if (d === 0) throw new RangeError("division by zero");
    const gcd = (a: number, b: number): number => b === 0 ? a : gcd(b, a % b);
    const g = gcd(Math.abs(n), Math.abs(d)) * Math.sign(d);
    return new Fraction(n / g, d / g);
  }

  /**
   * Adds two fractions.
   *
   * ```test
   * (Fraction.of(1, 2), Fraction.of(1, 3)): Fraction.of(5, 6)
   * (Fraction.of(1, 2), Fraction.of(1, 2)): Fraction.of(1, 1)
   * ```
   */
  static add(a: Fraction, b: Fraction): Fraction {
    return Fraction.of(a.#n * b.#d + b.#n * a.#d, a.#d * b.#d);
  }

  /** `n/d`, such as `1/2`. */
  toString(): string {
    return `${this.#n}/${this.#d}`;
  }
}

/**
 * Finds the smallest box around some points.
 *
 * A `pretest` block prepares values for the cases, or imports them from other
 * modules:
 *
 * ```ts pretest
 * const square = [new Vec(0, 0), new Vec(2, 0), new Vec(2, 2), new Vec(0, 2)];
 * ```
 *
 * Long cases stay on one line here and are broken into lines in the report:
 *
 * ```test
 * (square): { min: new Vec(0, 0), max: new Vec(2, 2) }
 * ([...square, new Vec(5, -1)]): { min: new Vec(0, -1), max: new Vec(5, 2) }
 * ([]): throws
 * ```
 */
export function bounds(points: Vec[]): { min: Vec; max: Vec } {
  if (points.length === 0) throw new RangeError("no points");
  const xs = points.map((p) => p.x), ys = points.map((p) => p.y);
  return {
    min: new Vec(Math.min(...xs), Math.min(...ys)),
    max: new Vec(Math.max(...xs), Math.max(...ys)),
  };
}

/**
 * Options of {@link clamp}. Interfaces are documented too.
 */
export interface ClampOptions {
  min: number;
  max: number;
}

/**
 * Restricts `n` to a range.
 *
 * ```test
 * (5, { min: 0, max: 3 }): 3
 * (-1, { min: 0, max: 3 }): 0
 * (2, { min: 0, max: 3 }): 2
 * ```
 *
 * Code blocks in other languages are shown but not run:
 *
 * ```sh
 * echo "not executed"
 * ```
 *
 * And `ignore` skips a block:
 *
 * ```ts ignore
 * clamp(1, undefined as never); // would throw
 * ```
 */
export function clamp(n: number, { min, max }: ClampOptions): number {
  return Math.min(max, Math.max(min, n));
}
