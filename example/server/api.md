# Users API

These examples call the API of [server.ts](server.ts), which
[testscript.ts](testscript.ts) starts before they run.

```ts pretest
async function get(path: string) {
  const res = await fetch(`http://127.0.0.1:4321${path}`);
  return { status: res.status, body: await res.json() };
}
```

## Get a user

```test
get("/users/1"): { status: 200, body: { id: "1", name: "Alice" } }
```

A user that does not exist is an error:

```test
get("/users/2"): { status: 404, body: { error: "not found" } }
```

## From TypeScript

```ts
const res = await fetch("http://127.0.0.1:4321/users/1");
const user: { id: string; name: string } = await res.json();
console.log(user.name);
```
