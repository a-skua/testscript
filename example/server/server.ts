/**
 * A tiny API to test with the `server` option. It keeps its data in memory,
 * so that every run starts from the same state.
 *
 * It uses only `node:` built-ins, to run under both Deno and Node.js.
 *
 * @module
 */

import { createServer } from "node:http";

const users = new Map([["1", { id: "1", name: "Alice" }]]);

createServer((req, res) => {
  const reply = (status: number, body: unknown) => {
    res.writeHead(status, { "content-type": "application/json" });
    res.end(JSON.stringify(body));
  };
  const [, resource, id] = (req.url ?? "").split("/");
  if (resource === "health") return reply(200, { ok: true });
  const user = resource === "users" ? users.get(id) : undefined;
  if (user) return reply(200, user);
  reply(404, { error: "not found" });
}).listen(4321, "127.0.0.1", () => console.log("listening on 4321"));
