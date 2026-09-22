# SwiftGo consumer API: alignment guidance

2026-09-21. Companion to `swiftgo-consumer-api-decisions-2026-09-21.md`.

Reviewed the current SwiftGo ownership code and the ongoing C bridge work in
`/Volumes/tmc/go/src/github.com/tmc/appledocs/swift-bridge/foundationurl`.
These are design recommendations based on source inspection. The cleanup
experiment and the original document's counts were not re-run.

## Recommended direction

Keep package-level constructors, explicit `Close`, uniform error results,
`OptionalT{Value, Some}`, and both mutating and value-returning methods. Omit
unlabeled argument positions, with deterministic collision handling that avoids
renaming existing methods when an overload is added. Keep the generated package
internal for now.

Hide the loading handle for packages whose image is selected by generation.
Initialize lazily and return load failures through constructors. State whether
initialization failures are cached; `sync.Once` makes them permanent for the
process. Do not infer every custom framework's loading needs from Foundation.

## Resolve ownership before adding cleanup

Decisions 2 and 8 belong together. Prefer a shared owner referenced by generated
wrappers, with separate destruction state retained by the cleanup. Explicit
close and cleanup must use the same destruction path. Wrapper checks must
recognize when that shared owner is closed.

Copying `*u` copies its pointer to `ManagedValue`, not the managed allocation or
pinner. A cleanup attached only to the original outer wrapper could therefore
destroy storage while a copied wrapper still references it. A `noCopy` marker
helps vet diagnose misuse; it is not compiler enforcement or runtime safety.

Before admitting cleanup, demonstrate actual Swift reference release exactly
once, explicit-close-then-GC behavior, uninitialized-storage handling, and safe
continued use while GC runs. Retain the buffer, pinner, metadata, and initialized
state without retaining the cleanup target. Audit `KeepAlive` placement and any
thread or executor requirements. Define how cleanup failures are reported.
Cleanup remains a best-effort backstop, not a replacement for explicit close.

Go's contract: https://go.dev/src/runtime/mcleanup.go

## Reuse from the C bridge

Use the C bridge as a source of consumer requirements and behavioral tests:
absence versus empty values, Unicode and encoding, relative resolution,
formatting and parsing options, resource ownership, and error identity.

Its cleanup releases a Swift-owned object through `FRelease`; this does not
prove SwiftGo can safely destroy a value in pinned Go storage. Its mixed error
signatures also deliberately make some closed-receiver calls panic. Keep
SwiftGo's uniform errors rather than adopting those signatures for compatibility.

Distinguish direct member translation from generated semantic adapters.
`URLFormatOptions` and `URLParseOptions` are useful examples of Go models that
express Swift behavior without reproducing its exact type structure. Such
adapters can be generated consumer API, provided their rules and semantics are
explicit and tested. No hand-written facade is required by this recommendation.

## Corrections to the initial rationale

- Current SwiftGo `URL.Close` bypasses handle generation checks and destroys the
  value even after handle closure. The claimed handle-close leak is stale.
  Also, `defer lib.Close()` followed by `defer u.Close()` closes the value first.
- The optional-string method table does not justify retaining errors on six
  unrelated scalar methods. Closed-receiver failures already justify them.
- Value-returning methods produce independent owned values; with errors and
  explicit lifetimes, they do not by themselves provide fluent chaining.

Align the two efforts on semantics and reusable tests. Treat the shared
ownership and cleanup contract as the remaining central design question, rather
than treating cleanup as an isolated measurement or the older API as a
compatibility requirement.
