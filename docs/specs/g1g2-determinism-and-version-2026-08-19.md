# G1's SDK half and G2's version half

Date: 2026-08-19. Branch: main-pi-session. Host: DEV.

Two of the five halves the Cut A closure audit left open, in the order the
owner ruled: replace the gate that stood in for "selected SDK inputs parse
deterministically", then build the mechanism the compatibility row asks for at
`Open`.

`[LIMIT]` DEV only, on every claim below. Nothing here has run on H27, and the
two hosts differ in macOS build — which is the axis G2's new check reads.

## What was found on the way in, and had to be fixed first

`[PROVED]` Two checked-in expectations in
`swiftinterface/swiftinterface_test.go` had never run. They were committed on
2026-08-13 (`77a52ac`, `aaad2fa`) INSIDE the raw string literal of
`TestExtensionProvenance`, appended after the fixture's first closing brace
rather than after the function, and they compiled — as string content.

    go test ./swiftinterface/ -run 'TestParseModuleFileResolvesExtension|TestCanonicalTypeSpelling'
    testing: warning: no tests to run

`[PROVED]` The proof nobody had ever run them is in the file itself: a later
mechanical rename swept `ParseModuleFile`'s result through the swallowed text
and left `decls := parsed.Decls` BELOW the closing brace of the function it
belongs to. No compiler accepted that line; no compiler ever saw it.

Both are restored as live code, unchanged, and both pass. Neither was deleted
and no expectation was adjusted. The swallowed text was also part of
`TestExtensionProvenance`'s parsed fixture; removing it leaves that gate's
`found != 5` intact and green.

This is the same defect class one more level down: a check whose verdict comes
from something other than the property it names. Here the check was not weak —
it was not running.

## G1: "selected SDK inputs parse deterministically"

### What was there

`[PROVED]` `swiftinterface/swiftinterface_test.go:208` `TestP4GateSDK` walked
the SDK, counted `.swiftinterface` files, parsed exactly ONE of them exactly
ONCE, discarded that parse's error (`parsed, _ := ParseFile(path)`), classified
its declarations, asserted nothing, and ended with `t.Logf`. It could not fail
except by the walk erroring, and it never parsed anything twice.

### What replaces it

`swiftgen/sdkdeterminism_darwin_test.go`,
`TestG1SelectedSDKInputsParseDeterministically`. Every requirement the owner
named:

- **Twice, element-wise.** Each selected interface is parsed twice and the two
  runs are compared fact by fact. Not a count — a count agrees when one
  declaration is gained and another lost. Not a digest — a digest says
  something moved and never what.
- **The parse error is a verdict.** `ParseModuleFile`'s error is a `t.Fatalf`
  naming the file and the module. Never `_`.
- **More than one file.** Two, and the gate fails if the manifest ever names
  fewer.
- **Non-vacuity.** A file that parsed to zero facts fails: agreement between
  two empty runs is not agreement.

`[PROVED]` It runs, and the numbers are the measurement, not the claim:

    CryptoKit: 606 facts agreed across two parses
    CoreML:    448 facts agreed across two parses

The fact per declaration is the whole struct (`%+v`), not a chosen handful of
fields, because a comparison over a field list can only see the fields someone
thought to list.

`[LIMIT]` "Selected SDK inputs" is read as the interfaces the checked-in
selection manifest names — `swiftgen/testdata/f0/f0-selection.json`, the
CryptoKit and CoreML arm64e interfaces of the SDK it pins BY BUILD — and not as
every `.swiftinterface` the host carries. That is the reading the roadmap's own
"explicit selection" gate uses (`generic-interop-roadmap-2026-08-14.md:134`).
The consequence is stated rather than hidden: the other ~886 interfaces in the
SDK are unmeasured and this gate does not claim them.

`[LIMIT]` The typealias table is a Go map and is sorted before comparison. That
is the one place this gate cannot see an ordering difference, and it is sorted
because Go randomizes map iteration — an unsorted comparison would report the
runtime's randomization as a parser defect on every run. A parser that changed
WHICH aliases it retained is still caught.

### The tooth

`swiftgen/sdkdeterminism_teeth_darwin_test.go`, one case, in the manifest: the parser
returns its declarations in map iteration order. It builds, loses no
declaration and changes no fact — a count, a set comparison, and a
"every expected name is present" check all stay green under it. Only the
element-wise comparison between two runs sees it.

`[PROVED]` Null control GREEN, then caught by an assertion.

The tooth fails loudly rather than skipping: the pinned SDK is resolved in
process first, because the gate SKIPS on a host without it and a skipped gate
passes, which the teeth harness would report as "no teeth" — a true sentence
about a gate that never ran.

## G2: "minimum OS ... enforced before a call"

### What was there

Nothing. `[PROVED]` `internal/cryptokit/cryptokit.gen.go`'s `Open` loaded the
image, opened the Swift runtime, and resolved symbols, with no OS read on the
path. `minimum_macos` was compared with declaration availability at GENERATION
time, which decides what is bound and says nothing about the host that loads
it. A package generated for macOS 26 and run on macOS 15 called straight
through.

### The mechanism

`swiftcall/minimumos_darwin.go`. `HostMacOS` reads `kern.osproductversion`
through `syscall.Sysctl` — no subprocess, no PATH, no cgo. `RequireMacOS`
compares the recorded deployment target with it and returns an error naming
both versions.

An empty minimum is an error, not a pass: a package with no recorded target is
one whose availability decisions cannot be reproduced, and reading "unknown" as
"any host will do" makes the check disappear exactly when it is needed.

The generator emits `const minimumMacOS` and calls `RequireMacOS` as the FIRST
statement of every generated `Open`, before the image is loaded. The committed
`internal/cryptokit` was regenerated through the manifest's own recorded
command; the drift gate is green.

### The gates

- `swiftcall/minimumos_darwin_test.go`
  `TestRequireMacOSComparesBothDirections`: nine table rows over a supplied
  host so both sides of the boundary can be measured without a second machine,
  plus both directions against the REAL host, so the gate cannot pass on a
  table while `RequireMacOS` reads something else.
- `swiftgen/version_darwin_test.go`
  `TestGeneratedOpenChecksTheHostBeforeLoading`: every committed generated
  package is read back from disk and its `Open` must check the target BEFORE it
  loads. The ORDER is the assertion — a check after the load enforces nothing
  "before a call", and a gate that grepped for the call would pass on it.
- The generator now emits a per-package
  `TestOpenRefusesAHostBelowTheDeploymentTarget` carrying both directions.

`[FOUND]` The ordering gate immediately found a second committed generated
package: `internal/coreaidelegates` carries no check, because its
`CoreAIDelegates` interface is absent on DEV and it cannot be regenerated here.
It is REPORTED by name with its reason and derived, not listed — the same
absence test the drift gate uses decides it — and the gate fails outright if
every package turns out to be unmeasurable, so a gate that measured nothing
cannot read as a gate that measured everything.

### The teeth

Three, all in the manifest, all `[PROVED]` with a green null control:

1. the host is read and never compared with the recorded target (`swiftcall`).
2. every host is refused, whatever the recorded target (`swiftcall`) — the
   direction the owner asked for by name: a check that refuses everything
   satisfies "an old host is refused" while breaking every host.
3. the generated `Open` checks the host after it has loaded the image
   (`internal/cryptokit`, on the tree copy).

Tooth 3 lands on the committed generated file because that is what this gate
reads and what a caller compiles. The emitter is tied to it from the other
side: `TestCommittedOutputIsCurrent` requires the committed bytes to be exactly
what the generator emits now.

`[LIMIT]` `kern.osproductversion` is not an unconditional oracle. Under
`SYSTEM_VERSION_COMPAT` the value a process reads is shimmed according to the
SDK its binary was linked against. It does not fire for a modern Go toolchain,
and that is the reason to write it down rather than discover it: an oracle that
lies only under conditions no test here creates.

`[LIMIT]` The refusing direction is measured against a fabricated target
("99.0"), never against a genuinely older host. No macOS 15 machine took part.
What is proved is that the comparison distinguishes a target above the host
from one below it. What is NOT proved is that a real older host fails in this
way rather than earlier, in dyld.

## C1's panic-escape mutations

`[FOUND, and now closed]` C1's named mutation "allow a panic to escape" had no
instance anywhere. The containment gates existed and the two recovers they rest
on were one deletion away from being untested, so a row read closed by counting
mutations would have counted these.

`swiftgen/panicescape_teeth_darwin_test.go`, two cases, both in the manifest and
both `[PROVED]` caught with a green null control: a panic escapes a lent value
closure (`swiftclosure/value_darwin_arm64.go`, gate `TestPanicIsContained`) and
a panic escapes an escaping closure (`swiftclosure/escaping_darwin_arm64.go`,
gate `TestEscapingPanicIsContained`).

Two and not one because there are two recovers: containment at the value shape
and at the escaping shape are separate code with separate gates, and a tooth on
one says nothing about the other. Each mutation removes only the recover and
leaves the deferred function, the error wrapping and the zeroing in place, so
the file still builds and the only thing that changes is whether the panic is
caught. Both gates run their panicking case in a subprocess, for C1's own
reason: above the callback is a Swift frame with no Go unwind information, so
an escaping panic is a dead process rather than a failed test.

## Changed expectations

- `TestP4GateSDK` is removed and replaced by
  `TestG1SelectedSDKInputsParseDeterministically`. It asserted nothing, so no
  expectation is lost; the reason it was vacuous is recorded in place at its
  old site.
- Every generated package's `Open` gains a refusal that did not exist before: a
  host below the recorded deployment target. Callers on such a host now get an
  error from `Open` where they previously got a call.

## Release

`[PROVED]` `go test -count=1 ./...` green. `[PROVED]` the four new/changed
teeth run green under `-tags swiftgenmutation`; the full tagged suite has not
been re-run end to end in this slice.

## Errata — 2026-08-22, generated-file names

[CORRECTED] Generated-file citations above use names changed by `9da3690`.
See `generated-file-rename-errata-2026-08-22.md` for the complete mapping and
the status of each cited line range. The original record is preserved above.
