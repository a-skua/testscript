// Runs the cases of a test block and prints the results.
//
// The programs of test blocks import this file, which testscript writes next to
// them. It is a module of its own so that nothing the programs import or
// declare, such as a Map or a Record, hides the globals used here. It runs under
// Deno and Node.js and needs no type definitions of either.

type Inspect = (v: unknown, options: Record<string, unknown>) => string;
const host = globalThis as unknown as {
  Deno?: { inspect: Inspect; exitCode: number };
  process?: { exitCode?: number };
  URL?: new (url: string) => object;
};
type Case = { line: number; throws: boolean; run: () => unknown; expected: () => unknown };

// The bytes of an object that does not have them as properties.
function bytesOf(v: object): Uint8Array | undefined {
  if (v instanceof DataView) return new Uint8Array(v.buffer, v.byteOffset, v.byteLength);
  if (v instanceof ArrayBuffer || Object.prototype.toString.call(v) === "[object SharedArrayBuffer]") {
    return new Uint8Array(v as ArrayBuffer);
  }
  return undefined;
}

// The toString functions of the runtime's classes, collected before the
// program runs. Not all of them are native code: Node.js writes Buffer's in
// JavaScript. Only the classes with a capital name are read, as reading some
// other globals has side effects, such as a warning for localStorage.
const builtins = new Set<unknown>();
function collect(scope: object, depth: number): void {
  for (const name of Object.getOwnPropertyNames(scope)) {
    if (!/^[A-Z]/.test(name)) continue;
    let v: unknown;
    try {
      v = (scope as Record<string, unknown>)[name];
    } catch {
      continue;
    }
    if (typeof v === "function") {
      for (let p = v.prototype; p; p = Object.getPrototypeOf(p)) {
        const d = Object.getOwnPropertyDescriptor(p, "toString");
        if (d && typeof d.value === "function") builtins.add(d.value);
      }
    } else if (typeof v === "object" && v !== null && depth > 0) {
      // Namespaces such as Intl and Temporal.
      collect(v, depth - 1);
    }
  }
}
collect(globalThis, 1);

// The string of an object whose toString is its own rather than a built-in
// one, such as that of a class of the program.
function ownString(v: unknown): string | undefined {
  if (typeof v !== "object" || v === null) return undefined;
  const f = (v as { toString?: unknown }).toString;
  if (
    typeof f !== "function" || builtins.has(f) ||
    /\{\s*\[native code\]\s*\}\s*$/.test(Function.prototype.toString.call(f))
  ) {
    return undefined;
  }
  return String(f.call(v));
}

// Whether each entry of a equals a different entry of b, in any order.
function equalEntries(a: unknown[], b: unknown[], seen: Map<object, object>): boolean {
  const rest = [...b];
  return a.every((x) => {
    // A failed attempt must not leave its assumptions in seen.
    const i = rest.findIndex((y) => equal(x, y, new Map(seen)));
    if (i >= 0) rest.splice(i, 1);
    return i >= 0;
  });
}

function equal(a: unknown, b: unknown, seen = new Map<object, object>()): boolean {
  if (Object.is(a, b)) return true;
  if (typeof a !== "object" || typeof b !== "object" || a === null || b === null) return false;
  if (Object.getPrototypeOf(a) !== Object.getPrototypeOf(b)) return false;
  if (seen.get(a) === b) return true;
  seen.set(a, b);
  // Objects with their own toString are compared by it, as those that keep
  // their content in private fields must be.
  // Either may have it: an own property, such as of an object literal, is
  // not on the prototype.
  const sa = ownString(a), sb = ownString(b);
  if (sa !== undefined || sb !== undefined) return sa === sb;
  if (a instanceof Date) return a.getTime() === (b as Date).getTime();
  if (a instanceof RegExp) return String(a) === String(b);
  if (a instanceof Number || a instanceof String || a instanceof Boolean) return Object.is(a.valueOf(), b.valueOf());
  if (host.URL && a instanceof host.URL) return String(a) === String(b);
  const bytes = bytesOf(a), others = bytesOf(b);
  if (bytes && others) return bytes.length === others.length && bytes.every((x, i) => x === others[i]);
  if (a instanceof Map) {
    const m = b as Map<unknown, unknown>;
    if (a.size !== m.size) return false;
    const isObject = ([k]: [unknown, unknown]) => typeof k === "object" && k !== null;
    for (const e of a) if (!isObject(e) && (!m.has(e[0]) || !equal(e[1], m.get(e[0]), seen))) return false;
    return equalEntries([...a].filter(isObject), [...m].filter(isObject), seen);
  }
  if (a instanceof Set) {
    const s = b as Set<unknown>;
    if (a.size !== s.size) return false;
    const isObject = (v: unknown) => typeof v === "object" && v !== null;
    for (const v of a) if (!isObject(v) && !s.has(v)) return false;
    return equalEntries([...a].filter(isObject), [...s].filter(isObject), seen);
  }
  const ka = Reflect.ownKeys(a), kb = Reflect.ownKeys(b);
  if (ka.length !== kb.length) return false;
  for (const k of ka) {
    if (!Object.prototype.hasOwnProperty.call(b, k)) return false;
    if (!equal((a as Record<PropertyKey, unknown>)[k], (b as Record<PropertyKey, unknown>)[k], seen)) return false;
  }
  return true;
}

let inspect: Inspect;

// Removes the stack frames of this file.
function withoutFrames(s: string): string {
  return s.split("\n").filter((l) => !/^\s+at /.test(l) || !l.includes(import.meta.url)).join("\n");
}

function show(v: unknown): string {
  try {
    const s = ownString(v);
    if (s !== undefined) return s;
  } catch {
    // Shown as the runtime shows it.
  }
  return withoutFrames(inspect(v, host.Deno
    ? { depth: 8, colors: false, strAbbreviateSize: 1000, iterableLimit: 200 }
    : { depth: 8, colors: false, maxStringLength: 1000, maxArrayLength: 200 }));
}

export async function run(cases: Case[]): Promise<void> {
  if (host.Deno) {
    inspect = host.Deno.inspect;
  } else {
    // A variable specifier keeps type checkers from needing @types/node.
    const util = "node:util";
    inspect = (await import(util)).inspect;
  }
  const results = [];
  for (const c of cases) {
    const r: { line: number; pass: boolean; actual?: string; error?: string } = { line: c.line, pass: false };
    try {
      let actual = c.run();
      if (actual instanceof Promise) actual = await actual;
      if (c.throws) {
        r.actual = show(actual);
        r.error = "expected to throw, but returned";
      } else {
        let expected = c.expected();
        if (expected instanceof Promise) expected = await expected;
        r.actual = show(actual);
        r.pass = equal(actual, expected);
      }
    } catch (e) {
      if (c.throws) {
        r.pass = true;
        r.actual = "throws " + (e instanceof Error ? String(e) : show(e));
      } else {
        r.error = e instanceof Error ? withoutFrames(e.stack ?? String(e)) : show(e);
      }
    }
    results.push(r);
  }
  if (results.some((r) => !r.pass)) {
    if (host.Deno) host.Deno.exitCode = 1;
    else if (host.process) host.process.exitCode = 1;
  }
  console.log(`\x00testscript:result:${JSON.stringify(results)}`);
}
