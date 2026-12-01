# TitanJerboa

**TitanJerboa** is an AST optimizer for the Tokype language. The name: **Titan** (powerful) + **Jerboa** (a fast little rodent). It runs before execution: it rewrites the AST so the program computes faster — **safely**.

**Design principle**: TitanJerboa is deliberately conservative. It only applies optimizations that are provably safe. Aggressive loop folding and pure-function pre-evaluation were removed in 0.0.4 because they were a source of silent-corruption bugs.

## What it does

**Constant folding** — evaluates constant expressions at optimization time:
```tokype
x = 7 + 6 + 5   // x = 18
```

**Dead code elimination** — removes unreachable code:
```tokype
if false:
    print("never")   // removed
end

while false:
    print("never")   // removed
end
```

**Namespace resolution** — expands `include` directives, prefixes imported functions and globals with the namespace name.

## Pass order

1. `resolveIncludes` — expand `include` directives (namespace prefixing, cycle guard)
2. `collectFunctions` + `collectVarValues` — gather functions and constant assignments
3. `constantFold` — constant folding, dead-code cleanup within expressions
4. `removeDeadCode` — remove unreachable statements

After the AST optimizer, two bytecode passes run:

5. `foldConstantsBytecode` — folds `LoadInt a; LoadInt b; Add` into `LoadInt (a+b)`
6. `eliminateDeadCode` — removes unreachable instructions and correctly remaps jump targets

## What was removed in 0.0.4

The following passes existed in 0.0.3 but were **removed** because they produced incorrect results:

| Removed pass | Why |
|---|---|
| `foldDynamicLoops` | Replaced loops with formulas like `n*(n+1)/2`. Incorrect for loops with side effects, non-unit steps, or non-trivial bodies. |
| `foldLoopToFormula` | Same as above; also had false positives on `for` with `step < 0`. |
| `foldFunctionCalls` (`isFibonacci`) | Matched any `f(n) + f(0)` pattern and replaced it with `fib(n)`, producing wrong results. |
| `optimizeCollections` (`optimizeListCreation`) | Ignored `Step` in `for` loops, turning `for i = 10, 0, -1: push(...)` into `repeat(..., -9)` → runtime error. |
| `substituteForBounds` | Rarely beneficial, sometimes changed semantics. |
| `optimizeControlFlow` (`simplifyFor`, `simplifyIf`) | Could rewrite loops in ways that broke with the new `globals` model. |
| `removeEmptyFunctions` | Removed functions that were still callable. |

All of the above may return in future releases once they are proven correct.

## What `constantFold` does **not** evaluate

- Expressions containing variables (`hasVariables`)
- Expressions containing user function calls (`hasUserFunctionCalls`)
- Expressions containing side effects (`hasSideEffectsInExpr` — `print`, `input`, `push`, `pop`, `ffi.load`, `ffi.call_*`)
- Expressions that evaluate to `null` or `nil` (since 0.0.4 — to avoid hiding panics like `null + 1`)

If evaluation would panic (e.g. `1 / 0`), the expression is left unchanged and the error surfaces at runtime with a proper diagnostic — never at compile time.

## Documentation

- [**README.md**](README.md) — overview and quick start
- [**SPEC.md**](SPEC.md) — full syntax reference with examples
