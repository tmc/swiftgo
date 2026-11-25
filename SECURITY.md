# Security Policy

## Supported Versions

Security fixes are applied to the `main` branch and the latest tagged release on supported macOS targets (`darwin/arm64`, plus limited `darwin/amd64` support).

## Reporting a Vulnerability

Please report suspected security vulnerabilities privately through [GitHub Security Advisories](https://github.com/tmc/swiftgo/security/advisories/new) rather than opening a public issue.

Include a minimal reproduction, affected package(s), Go and macOS versions, and the observed impact.

## Trust Boundary and `unsafe` Usage

`swiftgo` is a pure-Go (`CGO_ENABLED=0`) Swift ABI interop runtime built on `unsafe.Pointer`, raw ABI layouts, dynamic library loading, and `purego`. Crossing the Go/Swift ABI boundary is inherently unsafe if given untrusted or mismatched inputs:

- Callers are responsible for ensuring loaded dylib paths, symbol names, type metadata, calling conventions, and ownership/lifetime contracts match the target Swift binary.
- Passing invalid pointers, mismatched type descriptors, or unvalidated untrusted data directly to low-level ABI primitives (`swiftcall`, `swiftruntime`, `swiftclosure`) can cause memory corruption or process crashes.
- Bugs in `swiftgo`'s own retain/release balance, closure lifetime/revocation handling, Mach-O export parsing, or bounds checks when used as documented are in scope for security reports.
