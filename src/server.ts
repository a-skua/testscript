/**
 * Starts the server the examples talk to, and stops it afterwards.
 *
 * Only `node:` built-ins are used, as in `run.ts`.
 * @module
 */

import { type ChildProcess, spawn } from "node:child_process";
import process from "node:process";

/**
 * A server to start before the examples run, for examples that call an API.
 * See "Server" in the documentation of the module.
 */
export interface ServerOptions {
  /**
   * The command that starts the server, such as `deno task dev`. The shell
   * runs it in the working directory, so that `&&` and variables work, with
   * the environment of testscript.
   *
   * It must keep running until it is stopped: one that starts the server in
   * the background and exits, such as `docker compose up -d`, is an error.
   */
  command: string;
  /**
   * The `http:` or `https:` URL that tells whether the server is ready, such
   * as `http://localhost:4000/health`. The examples start once a `GET` of it
   * responds with a status below 500. So 404 counts too: check the path.
   *
   * The examples do not get it: they have the URLs they call themselves.
   */
  url: string;
  /**
   * What to do when something responds at `url` already. By default, `false`,
   * it is an error, as the examples might test an old version. With `true` that
   * server is used, `command` does not run, and it is left running afterwards.
   *
   * `!process.env.CI` uses the server you are developing with, but always
   * starts a new one in CI.
   */
  reuseExisting?: boolean;
  /**
   * How long the server may take until it is ready, in milliseconds. Defaults
   * to 60 000. After that it is stopped, and the run rejects with the end of
   * its output.
   */
  timeoutMs?: number;
}

/** A server that is ready. */
export interface Server {
  /** Throws when the server has exited or is being stopped. */
  assertRunning(): void;
  /** Stops the server, unless it was already running. */
  stop(): Promise<void>;
}

/** How long the server may take to exit before it is killed. */
const GRACE_MS = 5_000;
/** How long one request may take while waiting for the server. */
const REQUEST_MS = 5_000;
/** How often to look whether the server is ready or has exited. */
const POLL_MS = 100;
/** How much of the end of the server's output is kept for errors. */
const OUTPUT_LENGTH = 10_000;

const SIGNALS = ["SIGINT", "SIGTERM", "SIGHUP"] as const;

const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

/**
 * Whether a server that responds with this status is ready. An API may have
 * nothing to `GET` at its URL, so that errors of the client count too, while
 * a server or a proxy that is still starting responds with 502 or 503.
 *
 * ```test
 * (200): true
 * (302): true
 * (404): true
 * (405): true
 * (500): false
 * (503): false
 * ```
 */
export function isReady(status: number): boolean {
  return status < 500;
}

/** The status `url` responds with, or why it does not respond. */
async function request(url: string, ms: number): Promise<number | string> {
  try {
    // Node.js takes only integers.
    const timeout = Math.ceil(Math.min(ms, REQUEST_MS));
    const res = await fetch(url, {
      redirect: "manual",
      signal: AbortSignal.timeout(timeout),
    });
    await res.body?.cancel();
    return res.status;
  } catch (e) {
    const { message, cause } = e as Error;
    return cause instanceof Error && cause.message
      ? `${message}: ${cause.message}`
      : message;
  }
}

/**
 * Starts the server and waits until it is ready. Rejects, with the server
 * stopped, when it exits or does not respond in time.
 *
 * @example When it does not start
 * ```ts
 * import process from "node:process";
 * import { startServer } from "./server.ts";
 *
 * const url = "http://127.0.0.1:4500/";
 * const cases = [
 *   [{ command: "true", url: "ftp://127.0.0.1/" }, "."],
 *   [{ command: "true", url, timeoutMs: 0 }, "."],
 *   [{ command: "exit 3", url }, "."],
 *   [{ command: "echo starting; sleep 10", url, timeoutMs: 300 }, "."],
 *   [{ command: "true", url }, "no/such/dir"],
 * ] as const;
 * for (const [options, cwd] of cases) {
 *   await startServer(options, `${process.cwd()}/${cwd}`)
 *     .catch((e) => console.log(e.message));
 * }
 * ```
 *
 * @example A server that is running
 * ```ts
 * import { mkdtemp, rm, writeFile } from "node:fs/promises";
 * import { createServer as createNetServer } from "node:net";
 * import { tmpdir } from "node:os";
 * import process from "node:process";
 * import { startServer } from "./server.ts";
 *
 * // A free port, so that other runs of this example do not get in the way.
 * const port = await new Promise<number>((resolve) => {
 *   const probe = createNetServer().listen(0, "127.0.0.1", () => {
 *     const { port } = probe.address() as { port: number };
 *     probe.close(() => resolve(port));
 *   });
 * });
 *
 * // Responds with 503 at /busy, exits at /exit, and with 200 elsewhere.
 * const dir = await mkdtemp(`${tmpdir()}/testscript-`);
 * await writeFile(
 *   `${dir}/server.mjs`,
 *   `import { createServer } from "node:http";
 *   createServer((req, res) => {
 *     if (req.url === "/exit") process.exit(0);
 *     res.writeHead(req.url === "/busy" ? 503 : 200).end();
 *   }).listen(${port}, "127.0.0.1");`,
 * );
 * const run = "Deno" in globalThis ? "run -A" : "";
 * const command = `"${process.execPath}" ${run} server.mjs`;
 * const url = `http://127.0.0.1:${port}/`;
 * const responds = () => fetch(url).then((r) => r.status, () => "no");
 * const fail = (e: Error) => console.log(e.message.split("\n")[0]);
 *
 * const server = await startServer({ command, url }, dir);
 * console.log(await responds());
 *
 * // It is already running: an error, unless it may be used.
 * await startServer({ command, url }, dir).catch(fail);
 * const reused = await startServer({ command, url, reuseExisting: true }, dir);
 * await reused.stop();
 * console.log(await responds());
 * await startServer(
 *   { command, url: `${url}busy`, reuseExisting: true },
 *   dir,
 * ).catch(fail);
 *
 * // It exits while the examples run.
 * await fetch(`${url}exit`).catch(() => {});
 * while (true) {
 *   try {
 *     server.assertRunning();
 *     await new Promise((resolve) => setTimeout(resolve, 20));
 *   } catch (e) {
 *     fail(e as Error);
 *     break;
 *   }
 * }
 * await server.stop();
 * await rm(dir, { recursive: true });
 * ```
 *
 * @example Stopping it
 * ```ts
 * import { spawnSync } from "node:child_process";
 * import { mkdtemp, rm, writeFile } from "node:fs/promises";
 * import { createServer as createNetServer } from "node:net";
 * import { tmpdir } from "node:os";
 * import process from "node:process";
 * import { startServer } from "./server.ts";
 *
 * // A free port, so that other runs of this example do not get in the way.
 * const port = await new Promise<number>((resolve) => {
 *   const probe = createNetServer().listen(0, "127.0.0.1", () => {
 *     const { port } = probe.address() as { port: number };
 *     probe.close(() => resolve(port));
 *   });
 * });
 * const dir = await mkdtemp(`${tmpdir()}/testscript-`);
 * const listen = `import { createServer } from "node:http";
 * createServer((req, res) => res.end()).listen(${port}, "127.0.0.1");`;
 * await writeFile(`${dir}/server.mjs`, listen);
 * // Node.js does not keep a SIGTERM ignored by the shell: listen to it.
 * await writeFile(
 *   `${dir}/ignores.mjs`,
 *   `process.on("SIGTERM", () => {});\n${listen}`,
 * );
 * const run = "Deno" in globalThis ? "run -A" : "";
 * const command = `"${process.execPath}" ${run} server.mjs`;
 * const url = `http://127.0.0.1:${port}/`;
 * const responds = () => fetch(url).then((r) => r.status, () => "no");
 *
 * // A server that ignores SIGTERM is killed 5 seconds later.
 * const ignores = `"${process.execPath}" ${run} ignores.mjs`;
 * let server = await startServer({ command: ignores, url }, dir);
 * const start = performance.now();
 * await server.stop();
 * console.log(await responds(), performance.now() - start >= 5000);
 *
 * // Ctrl+C stops it too. Here another listener keeps the process running,
 * // so that the signal is not sent again.
 * const keep = () => {};
 * process.on("SIGINT", keep);
 * server = await startServer({ command, url }, dir);
 * const wait = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));
 * process.kill(process.pid, "SIGINT");
 * await wait(50);
 * process.kill(process.pid, "SIGINT"); // Once is enough.
 * await wait(50);
 * try {
 *   server.assertRunning();
 * } catch (e) {
 *   console.log((e as Error).message);
 * }
 * await server.stop();
 * process.off("SIGINT", keep);
 * console.log(await responds());
 *
 * // So does a process that exits while it runs.
 * const module = new URL("./server.ts", import.meta.url).href;
 * await writeFile(
 *   `${dir}/exit.mjs`,
 *   `import { startServer } from ${JSON.stringify(module)};
 *   await startServer({ command: ${JSON.stringify(command)}, url: "${url}" }, "${dir}");
 *   process.exit(0);`,
 * );
 * spawnSync(process.execPath, [...run.split(" ").filter(Boolean), `${dir}/exit.mjs`]);
 * console.log(await responds());
 * await rm(dir, { recursive: true });
 * ```
 */
export async function startServer(
  options: ServerOptions,
  cwd: string,
): Promise<Server> {
  const { command, url, reuseExisting = false, timeoutMs = 60_000 } = options;
  if (!/^https?:$/.test(URL.parse(url)?.protocol ?? "")) {
    throw new Error(`testscript: server.url must be an HTTP URL: ${url}`);
  }
  if (!Number.isFinite(timeoutMs) || timeoutMs <= 0) {
    throw new Error("testscript: server.timeoutMs must be a positive number");
  }

  const existing = await request(url, REQUEST_MS);
  if (typeof existing === "number") {
    if (!reuseExisting) {
      throw new Error(
        `testscript: a server is already running at ${url}: stop it, or set server.reuseExisting`,
      );
    }
    if (!isReady(existing)) {
      throw new Error(
        `testscript: the server running at ${url} responds with ${existing}`,
      );
    }
    return { assertRunning() {}, stop: () => Promise.resolve() };
  }

  const server = new ServerProcess(command, cwd);
  try {
    const deadline = performance.now() + timeoutMs;
    let last: number | string = "";
    while (true) {
      server.assertRunning();
      const left = deadline - performance.now();
      if (left <= 0) {
        throw server.error(
          `the server did not respond at ${url} within ${timeoutMs} ms (${
            typeof last === "number" ? `status ${last}` : last
          })`,
        );
      }
      last = await request(url, left);
      if (typeof last === "number" && isReady(last)) {
        server.assertRunning();
        return server;
      }
      await sleep(POLL_MS);
    }
  } catch (e) {
    await server.stop();
    throw e;
  }
}

/** A server that testscript started. */
class ServerProcess implements Server {
  readonly #child: ChildProcess;
  #output = "";
  /** Why the server is not running, once it is not. */
  #exited?: string;
  /** Set when the process and everything that has its output are gone. */
  #closed = false;
  #stopping?: Promise<void>;
  #interrupted = false;

  constructor(command: string, cwd: string) {
    // A process group of its own, so that the processes it starts can be
    // stopped too. Ctrl+C does not reach it: the signal handler stops it.
    this.#child = spawn(command, {
      cwd,
      shell: true,
      detached: process.platform !== "win32",
      stdio: ["ignore", "pipe", "pipe"],
    });
    // Read for as long as it runs: a full pipe would block the server.
    const keep = (s: string) =>
      this.#output = (this.#output + s).slice(-OUTPUT_LENGTH);
    this.#child.stdout!.setEncoding("utf8").on("data", keep);
    this.#child.stderr!.setEncoding("utf8").on("data", keep);
    this.#child.on("error", (e) => {
      this.#exited ??= `could not be started: ${e.message}`;
      this.#closed ||= this.#child.pid === undefined;
    });
    this.#child.on("exit", (code, signal) => {
      this.#exited ??= signal
        ? `was killed by ${signal}`
        : `exited with code ${code}`;
    });
    this.#child.on("close", () => this.#closed = true);
    for (const s of SIGNALS) process.on(s, this.#onSignal);
    process.on("exit", this.#onExit);
  }

  /** An error with the output of the server. */
  error(message: string): Error {
    const output = this.#output.trimEnd();
    return new Error(
      `testscript: ${message}\n${
        output ? `output of the server:\n${output}` : "the server has no output"
      }`,
    );
  }

  assertRunning(): void {
    if (this.#interrupted) throw new Error("testscript: interrupted");
    if (this.#exited) throw this.error(`the server ${this.#exited}`);
  }

  stop(): Promise<void> {
    return this.#stopping ??= this.#stop();
  }

  async #stop(): Promise<void> {
    this.#kill("SIGTERM");
    const deadline = performance.now() + GRACE_MS;
    while (!this.#gone() && performance.now() < deadline) await sleep(20);
    if (!this.#gone()) this.#kill("SIGKILL");
    // A process that left the group may still have the pipes.
    this.#child.stdout?.destroy();
    this.#child.stderr?.destroy();
    for (const s of SIGNALS) process.off(s, this.#onSignal);
    process.off("exit", this.#onExit);
  }

  /** Sends a signal to the group, and reports whether there is one. */
  #kill(signal: "SIGTERM" | "SIGKILL" | 0): boolean {
    const { pid } = this.#child;
    if (pid === undefined) return false;
    try {
      // Windows has no process groups.
      process.kill(process.platform === "win32" ? pid : -pid, signal);
      return true;
    } catch {
      return false;
    }
  }

  #gone(): boolean {
    return this.#closed && !this.#kill(0);
  }

  /** Stops the server, then lets the signal do what it does without it. */
  #onSignal = async (signal: typeof SIGNALS[number]) => {
    if (this.#interrupted) return;
    this.#interrupted = true;
    await this.stop();
    if (process.listenerCount(signal) === 0) process.kill(process.pid, signal);
  };

  /** The last chance, when something ends the process during the run. */
  #onExit = () => {
    this.#kill("SIGKILL");
  };
}
