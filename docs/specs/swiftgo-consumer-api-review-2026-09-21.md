# SwiftGo consumer API: recommended resolutions

2026-09-21. Review of `swiftgo-consumer-api-open-questions-2026-09-21.md`,
including the review visible in session FCE86DDC.

This is design guidance based on the documents and source inspected during the
review. It does not claim new runtime measurements or verification of counts.

## Direction

Keep the settled consumer surface: generated packages, package-level constructors
where appropriate, explicit Close, uniform error results, OptionalT structs,
both mutating and value-returning operations, and noCopy as a vet aid. Keep the
package internal while these contracts settle.

Resolve ownership next. Loading and overload naming can be specified alongside
it; async and semantic adapters need not block this work.

## Q1: shared lifetime, with cleanup as the intended backstop

Choose the architecture behind option A: all wrapper copies reference one
lifetime owner, and the cleanup retains separate destruction state without a
reference back to that owner. Explicit close and cleanup use the same release
path. Keep cleanup admission conditional on the stated runtime evidence.

Do not require a generated owner type for every Swift type. This is a runtime
responsibility that should be implemented once. Either a common owner around
ManagedValue or a ManagedValue refactored to reference separate destruction
state can express it. The current field layout does not make option B a
permanent rejection of cleanup; changing that layout remains possible.

The minimum contract should be:

- Wrapper copies alias one lifetime; copying a Go wrapper does not copy the
  Swift value or grant another ownership claim.
- Close through any alias invalidates all aliases. Repeated Close is safe.
- Nil, zero, closed, and consumed wrappers are rejected before entering Swift.
- Consuming transfer disables later destruction of the transferred value.
- Collection of one wrapper cannot release storage reachable through another.
- Cleanup cannot release storage during a live foreign call. KeepAlive must
  protect the shared owner through the final use, including borrowed arguments.
- The required code image and metadata remain valid through destruction.

Both Destroy and Discard end the caller's right to use storage. They need
different release actions, but need not produce different public closed states.
Add state distinctions only where they govern an actual transition or diagnostic.

Retain the existing prohibition on concurrent use of the same value, including
Close through another alias. Do not promise concurrent method/Close safety as a
side effect of this redesign. Cleanup still needs correct lifetime ordering and
any synchronization its implementation requires. A mutex or atomic closed flag
alone would not protect a method after it checks the flag and enters Swift.

For cleanup reporting, my preference is a shared runtime diagnostic path that
reports destruction failures and allows tests to observe them. Avoid generating
a reporting API in every framework package. Successful fallback cleanup need
not log on every collection. Explicit Close continues to return its error.
Specify the disposition after a failed destruction attempt; do not silently
retry an operation whose partial effects are unknown.

Acceptance needs actual Swift release evidence, close-then-GC, uninitialized and
consumed storage, copied wrappers, continued use under GC, and applicable thread
or executor constraints. A callback counter alone does not prove native release.
Go cleanup semantics remain the governing contract:
https://go.dev/src/runtime/mcleanup.go

## Q2: explicit loading policy

Choose option A as the default configuration model, with one correction: a
runtime-derived path does not inherently require a public handle. The relevant
choice is whether the package owns image selection or the caller needs to
select images or maintain independent instances.

For Foundation, use a hidden lazy singleton and cache initialization failure.
Document that callers receive that failure on subsequent constructor calls.
Accept this as policy; do not claim an absolute framework path proves that a
load failure can never be transient.

For caller-selected images, retain explicit Open and an exported handle. Keep
path discovery, retry, and unloading as distinct concerns. An exported handle
does not by itself imply that unloading is safe or supported.

Preserve an internal constructor/loader seam for negative tests. Test the lazy
initialization helper with fresh private instances rather than resetting the
production singleton between tests. Avoid a public path setter and its ordering
rules. Select the policy explicitly in generator configuration rather than
inferring it solely from whether a path is absolute.

## Q3: prefer loud breaks while internal

Choose option C for now: deterministic names and an explicit collision-induced
API break, with a useful generation diagnostic. Never redirect an existing
alias using a stateless tie-break.

This deliberately relaxes the earlier request for names that never change.
Before offering public compatibility guarantees, persist a signature-to-name
mapping and validate it during generation. A map first created when a collision
appears needs prior API information or an explicit choice to identify the
incumbent; the current overload set alone cannot supply that history.

The decision document should state this tradeoff directly instead of promising
both stateless generation and unconditional name stability.

## Q4: test the rejection, without requiring a crash demonstration

The source-established null receiver is sufficient reason to fix the path.
Describe its consequence as an invalid foreign call with a possible crash.
The essential regression is that closing one wrapper causes calls through a
copy to return ErrClosed before foreign execution.

A subprocess can contain the unsafe baseline if that evidence is wanted. Its
signal is not a prerequisite for choosing the ownership contract. Record
honestly whether the baseline was exercised or only inspected.

## Remaining consumer contracts

FCE8 correctly identifies concurrency, availability, error identity, and loader
testing as missing detail. Specify these for the current synchronous surface:

- Document concurrency restrictions at the wrapper level, including aliases.
- Make closed-value and unsupported-availability failures matchable, and retain
  native error identity where it is available. Do not rely on localized text.
- Define when loading fails and whether an unavailable member prevents package
  initialization or fails only when called.
- Demonstrate loader failures without depending on the process-global singleton.

Async cancellation and context behavior belong in the later async contract.
Do not expand this ownership change into designing that entire surface.

## Alignment with the C bridge effort

Use the C bridge for test scenario ideas and consumer examples. Derive expected
results independently. Its FRelease cleanup does not establish SwiftGo's pinned
storage destruction behavior, and its mixed panic/error signatures are not a
compatibility requirement.

Generated semantic adapters remain compatible with the generated-package rule.
Design them against admitted native operations and concrete caller needs; defer
their implementation until those inputs exist.

## Suggested next artifact

Write one small runtime ownership contract covering the state transitions,
cleanup target and argument graph, alias behavior, error disposition, and
concurrency boundary. Use it to drive implementation and focused verification.
Update the decisions document to match these resolutions, retaining the
open-questions document as the current review index.
