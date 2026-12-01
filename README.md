<div align="center">
  <img src="assets/logo.png" alt="Tokype Logo" width="300" />
  <h1>Tokype</h1>
  <p><strong>A simple, expressive, AST-interpreted programming language with static loop-folding optimization.</strong></p>
  <p><em>This language is held together by the creator's luck.</em></p>

  <p>
    <a href="https://github.com/Glizdork/Tokype/releases"><img src="https://img.shields.io/github/v/tag/Glizdork/Tokype" alt="Version" /></a>
    <img src="https://img.shields.io/github/go-mod/go-version/Glizdork/Tokype" alt="Go Version" />
    <a href="License"><img src="https://img.shields.io/github/license/Glizdork/Tokype" alt="License" /></a>
  </p>
</div>


---

# Tokype programming language

**Version**: 0.0.4

Creator: Glizdork.

The license is located in the same folder as the executable file. It is recommended to review the license before use.

## What is Tokype?

Tokype is a simple, fast programming language with:

- **Soft typing** — `"x = " + 5` works
- **TitanJerboa** — safe AST optimizer (constant folding, dead code elimination, namespace resolution)
- **Unique operators** — `"hello" - "l"`, `[1, 2] * 3`, deep equality for lists and maps
- **Include** + namespaces
- **FFI** — call native libraries (`.so` / `.dll` / `.dylib`)
- **Library manager** — `tokyport` for installing libraries from GitHub
- **Stable core** — all errors reported as `file:line:col: error: ...`

## Quick start

```tokype
funct main():
    print("Hello, world!")
end

main()
```

Or simply:

```tokype
print("Hello, world!")
```

## CLI commands

| Command | Description |
|---------|-------------|
| `tokype <file>.tp` | Run script |
| `tokype ast <file>.tp` | Show AST |
| `tokype bc <file>.tp` | Show bytecode |
| `tokype version` | Show version |
| `tokype help` | Show help |
| `tokype license` | Show license |

## FFI

```tokype
include "conv"
ffi.load("./libmylib.so")

# Simple
r = ffi.call_int("add", 2, 3)           // 5
s = ffi.call_string("greet", "world")   // Hello, world!

# Precise
a = conv.to_i64(2)
b = conv.to_i64(3)
r_ptr = ffi.call_raw("add", a, b)
r = conv.from_i64(r_ptr)                // 5
```

FFI is **not sandboxed**. Do not load untrusted `.so` / `.dll` files. Invalid pointers cause segfaults. String length is capped at 1 MB.

## Library manager

```bash
tokyport init                    # create TokypeHelper.json
tokyport search <query>          # search GitHub for libraries
tokyport install <owner>/<repo>  # install a specific repository
tokyport list                    # list installed libraries
tokyport update                  # update all installed libraries
tokyport remove <name>           # remove a library
```

Libraries are imported with `include "name"` and resolved from the local cache directory.

## Configuration

`TokypeHelper.json` in the script directory:

```json
{
  "limit": 50000000,
  "mem": 0,
  "max_depth": 10000,
  "libs": ["testlib"]
}
```

## Stability

Tokype **0.0.4** ships with a **stable core**. The lexer, parser, optimizer, compiler, and VM do not crash on valid or invalid programs; all errors are reported as diagnostics with `line:col`.

## Documentation

- [**SPEC.md**](SPEC.md) — full syntax reference with examples
- [**TitanJerboa.md**](TitanJerboa.md) — optimizer description

Good luck!
