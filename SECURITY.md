# Security Policy

## Supported Versions

Tokype is in early active development. Security updates are currently applied only to the latest released version.

| Version   | Supported          |
| --------- | ------------------ |
| `0.0.4`   | :white_check_mark: |
| `< 0.0.4` | :x:                |

## Security Model & Scope

Tokype is a bytecode-compiled language written in Go. Source code is parsed into an AST, optimized by TitanJerboa, compiled to bytecode, and executed by TVM (a register-based virtual machine).

* **Execution Privileges:** Scripts run with the same privileges as the host process without sandboxing. Executing untrusted third-party scripts is **not safe by design**, and host access by a script is not considered a vulnerability.
* **FFI:** The foreign function interface is **not sandboxed**. Loading untrusted `.so` / `.dll` / `.dylib` files is equivalent to running arbitrary native code — do not do it. Passing invalid pointers to `ffi.readString` / `ffi.call_string` causes a segfault (inherent to FFI, not a vulnerability). String length is capped at 1 MB.
* **In Scope:** Any bug that causes an unhandled Go runtime panic, crash, or infinite hang when processing malformed or valid code — in the lexer, parser, optimizer, compiler, or VM.

## Reporting a Vulnerability

**Please do not open public GitHub Issues for security vulnerabilities.**

To keep communication private and organized, please submit all reports exclusively through GitHub's built-in **Private Vulnerability Reporting** feature:

1. Navigate to the **Security** tab of this repository.
2. Click **Advisories** in the left sidebar (or **Report a vulnerability**).
3. Fill out the private form with the details of the issue.

### What to include in your report:
* Tokype version (`0.0.4` or commit hash)
* A minimal code snippet reproducing the crash or optimizer hang.
* Expected vs. actual behavior.

## Response Timeline
Tokype is maintained by an independent developer:
* **Initial response:** Within **3–7 days**.
* **Disclosure:** Please refrain from publicly disclosing the issue until a fix is released.
