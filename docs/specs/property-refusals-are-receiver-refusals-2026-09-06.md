# The property-accessor cluster is a receiver cluster — measurement record

Date: 2026-09-06. Branch main-pi-session at 23793f8 (the census run below
predates d04d655, which adds only scripts and no Go file). Measured in the
checkout /Volumes/tmc/go/src/github.com/tmc/swiftgo itself, not in a
worktree. Host m4max.local, macOS 26.6.2, arm64. Swift 6.3.3
(swiftlang-6.3.3.1.3), SDK MacOSX 26.5, target arm64-apple-macosx26.0.

This record says what the largest refusal cluster in the SDK census actually
is. The short form: it is not a property problem. 87.4% of it is one
upstream fact — no owned value of the parent type exists to place in the
self register — and the accessor symbol is nameable throughout.

## How to reproduce

    GOWORK=off go run ./cmd/sdkcensus -detail /tmp/census-detail.jsonl

then partition the rows whose `reason` is one of the three property strings
below, using only fields in that JSONL:

    no parent_kind                  -> B
    parent_kind == "protocol"       -> A
    receiver_bound                  -> D/E
    otherwise                       -> C

## The population

8294 declarations carry one of three refusal strings:

    5078  unsupported property type
    2936  property accessor is unresolved or unsupported
     280  unmeasured: property; no accessor symbol is mangled or called

This is a complete enumeration of those strings, not a sample.

## The partition

    C  no receiver wrapper for the parent type   7252  (87.4%)
    A  parent is a protocol                       390  ( 4.7%)
    D/E receiver wrapper exists                   372  ( 4.5%)
    B  no parent_kind; refused before anything     280  ( 3.4%)

C splits by reason string as 4496 "unsupported property type" + 2756
"property accessor is unresolved or unsupported".

## The load-bearing result

Joining each C parent to its own `kind == "init"` rows on
(framework, parent_type):

    distinct C parents                  2600
    C parents with any init row         1414
    C parents with no init row at all   1186
    C parents with an ACCEPTED init        0

The join is not vacuous: 2384 refused init rows land on C parents, led by
generic receiver parent (699), initializer is ambiguous or unsupported
(626), frozen receiver (430), receiver parent has inheritance or
conformance (174), and receiver parent is not a resilient struct (141).

Zero is therefore a measured zero and not a zero-row join. This matters
because the first derivation of this number here used `kind ==
"initializer"`, which matches nothing in the JSONL; it returned 0 accepted
out of 0 joined and looked identical to the real result.

## What follows

No property-side fix moves C. The accessor symbol exists and is nameable
for these rows; what is missing is a value to put in self. Combined with
the census `receiver-shape` cluster, on the order of 16,000 refused
declarations — roughly half of everything that is neither impossible nor
out of scope — are governed by value provenance rather than by properties,
extensions, or accessors.

The unit of work is therefore "why does this parent have no usable
initializer", not "why is this property refused". Unblocking one
initializer mechanism unblocks every property, method and subscript of that
parent at once.

## What is NOT established by this record

- Whether `extension-shape` is downstream of the same receiver fact. Never
  checked by anyone.
- The per-parent breakdown of why C parents lack an initializer. An earlier
  derivation reported 2990 parents with no public initializer and 1526
  ambiguous; re-derived here on (framework, parent_type) those are 1186 and
  626. The unit differs and the discrepancy is unresolved. The zero above is
  unaffected: a join impurity can only inflate the joined set, and nothing
  accepted appeared in it.
- Bucket A is NOT-A-DIRECT-SYMBOL, not impossible. No per-conformance `TW`
  entry is exported, but `WP` witness tables and 664 `Tq` method descriptors
  are. Whether a witness slot is reachable from Go is unestablished either
  way.
- Bucket B (280) is refused before anything is attempted, so nothing has
  been measured about whether those accessors are nameable.
- No bucket-C declaration has been executed, and none can be without first
  supplying the self value C lacks.
