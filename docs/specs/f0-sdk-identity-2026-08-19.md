# F0's SDK pin becomes an identity: search by build, refuse by name

Date: 2026-08-19. Branch: main-pi-session.

The F0 gate pinned its SDK by absolute path and `SDKSettings.json` `Version`.
Both halves held on two hosts carrying two different SDKs, and the gate found
out only when a CryptoKit interface digest disagreed downstream. This record is
the replacement and the evidence that chose its shape.

Third occurrence of one disease: an identifier that does not capture what
determines the bytes. Path is a location. Version is a release train.

## The diagnosis: the SDK can name itself, and the pin read the wrong file

`[PROVED]` The two SDKs disagree on the exact file the manifest names:

    DEV  Xcode-beta MacOSX27.0.sdk   438e51dae27430fc2d243c9bf644f4106007e99a7958965c828af23926e82c90
    H27  Xcode-beta MacOSX27.0.sdk   67f82dbb7e62ab26f89a3d4cce0a8d54dd4d02554aa66fd28665a2c81c13e7d0

`[PROVED]` Every field the pin used AGREES across them: `CanonicalName
macosx27.0`, `Version 27.0`, `DisplayName macOS 27.0`, `MinimalDisplayName`,
`DefaultDeploymentTarget 27.0`, `MaximumDeploymentTarget 27.0.99`, `IsBaseSDK
YES`.

`[PROVED]` The field that distinguishes them is `ProductBuildVersion` in
`<sdk>/System/Library/CoreServices/SystemVersion.plist` — DEV `26A5406c`, H27
`26A5368f`. It is a regular 602-byte file INSIDE the SDK root, not a symlink
into the host's `/System`, so it is SDK-carried and not a property of the
machine reading it.

`[PROVED]` This is not a different key in the file the pin already read.
`ProductBuildVersion` appears zero times in the whole rendered
`SDKSettings.plist`. The pin was reading a file that does not carry the name.

### Two discriminators rejected, and why

`[PROVED]` `SDKSettings.json` is not byte-identical across the rows
(`dc95454a…` against `855868bc…`), so it was available. A leaf-by-leaf diff
finds exactly four differing fields and all four are one thing: a Mac-Catalyst
deployment-target table (`/SupportedTargets/iosmac/ValidDeploymentTargets` has
`26.6.1` and `27.0` on DEV, `27.0` only on H27; `/VersionMap/iOSMac_macOS/26.6.1`
and `/VersionMap/macOS_iOSMac/26.6.1` DEV-only). That names what the SDK can
TARGET, not which SDK it is. A pin keyed on it works on this pair by accident.

`[PROVED]` `BuildID` differs too (`297B5BE6-…` against `1EAC862C-…`) and is
worse: a GUID with no ordering and nothing readable in a refusal message.

`[PROVED]` The toolchain build correlates — swiftlang `6.4.0.30.4` / driver
`1.168.6` / Xcode `27A5237l` on DEV against swiftlang `6.4.0.23.5` / driver
`1.168.2` / Xcode `27A5209h` on H27 — and is the wrong object. `[LIMIT]` Those
describe the Xcode install; the bytes this gate hashes come out of the SDK
directory, so the identifier has to as well.

## The shape: metadata narrows, content decides

The build is NOT a digest of the SDK's content. It names the OS release the SDK
ships for. So the fix claims something weaker and true: the build is strictly
finer than the version, it separates these SDKs, and **the content digest still
decides**. Metadata narrows the candidate set; the hash verifies. That division
is written into `verifySelection` and into the type comment on `selectionSDK`, because the
failure mode being guarded against is the next reader taking a matching build as
proof and dropping the hash.

What makes this different from "resolve to some 27.0 and then trust a digest" is
not the extra field. It is that the resolver **searches** `sdkSearchGlobs` for
the SDK carrying the frozen build instead of trusting an absolute path. The path
survives as a hint that only breaks ties among SDKs which already answered to
the build, and it selects nothing on its own.

`swiftgen/selection_gate_test.go` — `selectionSDK.Build`, `sdkProductBuildVersion`,
`plistStringValue`, `searchSDKs`, `resolveSelectionSDK`, `verifySelection`,
`selectionCheckArgs.reads`.

## What the search found, and it is the strongest result here

`[PROVED]` H27 carries the frozen build after all — in CommandLineTools, not in
Xcode-beta:

    /Library/Developer/CommandLineTools/SDKs/MacOSX27.0.sdk   build 26A5406c
    /Applications/Xcode-beta.app/.../SDKs/MacOSX27.0.sdk      build 26A5368f

`[PROVED]` And that SDK's CryptoKit interface hashes to
`438e51dae27430fc2d243c9bf644f4106007e99a7958965c828af23926e82c90` — the frozen
value, exactly. The old pin walked past the right SDK because the right SDK was
not at the frozen path.

So the failing comparison was never a disagreement about content. It was the
gate reading the wrong SDK. Resolving by build fixes it by SELECTION: the frozen
digest was not touched and nothing was re-frozen on H27.

`[LIMIT]` This is now a second row for build-names-bytes: two hosts, two
different install locations, one build, identical interface bytes. It is
stronger than one row and it is still not proof. Two SDKs stamped with one
`ProductBuildVersion` and different interface bytes would refute it, and the
code does not depend on it being true — the digest is compared either way.

## Teeth

`swiftgen/selection_gate_test.go`, `TestF0SDKPinMutationTeeth`.

- `a host carrying a different build is refused BY NAME` — the refusal must
  contain BOTH builds. Naming only the pinned one leaves a host reading a hex
  digest to learn which SDK it has, which is the defect this replaced.
- `the refusal happens BEFORE any content is read` — asserts `reads == 0`, plus
  a control that the unmutated run reads nonzero. An error alone is the outcome
  of both orders; only the read count separates them.
- `absent pinned SDK path, matching build found by search` — the search reaches
  the right SDK when the path hint is unusable. Without this case the search is
  untested and the code is a path pin wearing a search.
- `a build match still compares the content digest` — build matching, frozen
  hash corrupted, must be RED.
- `an SDK with a different build is refused, whatever it is pinned at` — a
  resolvable wrong SDK is present-and-disagreeing, so it FAILS and does not
  skip, and the tooth asserts `reads != 0` to prove it reached the comparison.

`[PROVED]` Four mutations, each on a copy held outside the tree and restored
byte-identical, each reddening the case that names it:

    build check dropped (match on version alone)   refused-BY-NAME RED, order tooth RED
    resolution trusts the pinned path again        search tooth RED
    content digest not compared                    digest tooth RED
    content read before identity is settled        order tooth RED

### A tooth that first survived by disappearing

`[PROVED]` The search mutation initially came back GREEN. The cause was not the
mutation: `TestF0SDKPinMutationTeeth` decided whether to skip by calling the
same resolver the teeth mutate, so a resolver that refuses everything made the
whole test SKIP. A mutation had made its own gate vanish.

The skip decision now scans `searchSDKs` for the frozen build directly, which
no resolver mutation can influence. That also de-tautologized the control: the
`unmutated pin resolves to the frozen SDK` case previously compared the
resolver's answer against the resolver's answer.

`[PROVED]` One further hole found the same way: `MacOSX27.0.sdk` symlink-dedupes
behind `MacOSX.sdk`, so the pinned path was never among the candidates and the
tie-break could not fire. `searchSDKs` now searches the hint first, ordering
only. And `sameSDK` compares roots through `EvalSymlinks`, because a test
comparing the strings would be asserting which of one SDK's several names the
search reached first.

## Release commands

`[PROVED]` DEV `go test -count=1 ./...`: green, exit 0.
`[PROVED]` DEV `go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/`:
`ok github.com/tmc/swiftgo/swiftgen 1257.262s`, exit 0 (real 20m58.2s).
`[PROVED]` H27 (`tmc2@10.0.76.103`), `go test -count=1 -run TestF0 ./swiftgen/`:
`ok`, and verbosely all six pin teeth PASS with none skipped. H27 resolves to
`/Library/Developer/CommandLineTools/SDKs/MacOSX.sdk`
(realpath `MacOSX27.0.sdk`).

## Changed expectations

`swiftgen/testdata/f0/f0-selection.json` — `sdk` gains `build: 26A5406c`. No
frozen digest changed and no hash was re-frozen; one identity field was added.

`swiftgen/selection_gate_test.go` — the tooth `absent pinned SDK path`
becomes `absent pinned SDK path, matching build found by search`, and its
expectation inverts: the same mutation that previously required a REFUSAL now
requires the search to SUCCEED. The case is not deleted and the mutation is
unchanged. Refusing on an absent path would be preserving the old defect as a
test, because the path no longer decides anything; what the mutation now proves
is the property the fix rests on.

`swiftgen/selection_gate_test.go` — `resolveSelectionSDK` no longer refuses on a
version disagreement at the pinned path, because it no longer resolves by path.
The version check survives inside the search: an SDK carrying the pinned build
while reporting a different version is a refusal that names both versions.

## Limits

`[LIMIT]` `ProductBuildVersion` names the OS release the SDK ships for, not its
content. Measured on three SDK directories across two hosts.

`[LIMIT]` `sdk.path` is now a hint. It breaks ties and names the SDK in a
message; it decides nothing. A field that no longer decides anything should be
documented as a hint or removed rather than left looking authoritative — it is
documented as one here and in the `selectionSDK` type comment, and removing it is a
later call than this slice.

`[LIMIT]` `selectionCheckArgs.reads` is not safe under `t.Parallel`. Nothing in this
package runs these cases in parallel, and the counter exists only so the order
tooth has something to read.
