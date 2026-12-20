# Using the math library

A Markdown file given to testscript is tested too. It has no exports of its own,
so a `pretest` block imports what the cases call:

```ts pretest
import { add, divide, Vec } from "./math.ts";
```

## Adding

```test
add(1, 2): 3
Vec.add(new Vec(1, 2), Vec.zero()): new Vec(1, 2)
```

## Dividing

[Dividing by zero][zero] is an error:

```test
divide(6, 3): 2
divide(1, 0): throws
```

A `ts` block is a program of its own, which imports what it needs:

```ts
import { mean } from "./math.ts";

console.log(await mean([1, 2, 3]));
```

[zero]: https://en.wikipedia.org/wiki/Division_by_zero
