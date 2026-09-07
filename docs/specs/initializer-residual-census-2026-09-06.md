# Residual initializer refusals

Measured 2026-09-06 in `/Volumes/tmc/go/src/github.com/tmc/swiftgo`, branch
`main-pi-session`, baseline commit `accd4efde6ad071ab65b869c9c6b5b5fb795c5fa`.
The retained census summary records two dirty paths; this is a checkout
measurement, not a claim about a clean commit. Host m4max.local, macOS 26.6.2
(25G83), arm64, Swift 6.3.3, MacOSX SDK 26.5, deployment target 26.0.
The detail file contains 50,694 declarations and has SHA-256
`70e6cc4112e4553afe81735b22b9674b49f6d0fa0a903b0eb57e78242dcbc15c`.
The successor independently re-enumerated that retained file; the counts below
are baseline counts, not an estimate of gains from a generator change.

## Reproduction

From the checkout containing the census target flag and analysis script:

```sh
mkdir -p ~/tmp/swiftgo-initializers
GOWORK=off go run ./cmd/sdkcensus -target 26.0 \
  -o ~/tmp/swiftgo-initializers/summary.json \
  -detail ~/tmp/swiftgo-initializers/detail.jsonl
python3 scripts/census_initializers.py ~/tmp/swiftgo-initializers/detail.jsonl
```

Keep the summary's commit, dirty-path count, SDK version and target with each
new result. The script prints the input hash and join populations. The retained
baseline is `~/tmp/claude-p0/census-detail-accd4ef.jsonl` on the measured host.

## Complete enumeration

Select rows whose reason is exactly `initializer is ambiguous or unsupported`.
There are 1,084, all `kind == "init"`, on 802 distinct `(framework, parent_type)`
keys. Joining those keys to all of their own initializer rows touches 1,351
rows. Of the 1,084 selected rows, zero have `parent_frozen` and zero have
`parent_generic`. This string is residual after those earlier refusal gates.

Apply these rules in order, using only detail fields:

| Bucket | Rule over the parent's initializer rows | Selected rows |
| --- | --- | ---: |
| P3 | At least one has an empty reason (accepted) | 119 |
| P0 | Exactly one initializer row exists | 481 |
| P1 | Every initializer row has the selected reason | 339 |
| P2 | Otherwise | 145 |

For 481 of 1,084 rows (44.4%), there is no second enumerated initializer to
be ambiguous with. The label does not identify the blocking mechanism.
This does not prove that the census enumerates every possible Swift overload,
inherited initializer or extension; the claim is about the complete JSONL
population and this generator's fallback label.

In `swiftgen/swiftgen.go`, `receiverRefusal` emits this string after parent-shape
checks. `buildReceiverBinding` can fail metadata mangling/probing before its
initializer loop. Within that loop it checks parameter admission, mangling
module, initializer mangling/probing and result convention; constructor naming
can also refuse a candidate later. The handoff's list of four checks described
only part of that function. A single residual string cannot distinguish them.

## Parameter spelling axis

Split the `identity` initializer arguments on commas outside nested brackets,
then remove each argument label. Compare the resulting spellings to the types
admitted by `receiverParamType` AND the whitelist in `receiverParams`:
Int, Int64, String, Bool, Double, Float, Int? (qualified or unqualified), plus
CGFloat/CoreFoundation.CGFloat and TimeInterval/Foundation.TimeInterval.
These lower to int, int64, string, bool, float64, float32 or OptionalInt.

| Bucket | At least one spelling outside the set | All spellings admitted |
| --- | ---: | ---: |
| P0 | 299 | 182 |
| P1 | 292 | 47 |
| P2 | 123 | 22 |
| P3 | 119 | 0 |
| Total | 833 | 251 |

This corrects the handoff's 834/250 split: the sole initializer of
`TipKit.Tips.MaxDisplayDuration` takes `Foundation.TimeInterval`, which the
current source admits as float64. The zero in P3 touches all 119 P3 rows;
these are also exactly the selected rows with `receiver_bound == true`.

This is a spelling axis, not an execution trace of `receiverParams`.
Ownership and inout checks can still fail, and the identity may itself be
incomplete. The script detects 34 label fragments where types should be,
including the handoff's 20 copies of
`Foundation.URL.init(filePath: directoryHint:relativeTo:)` and 14 others.
They stay in the outside column as unparseable, not as a proved type rejection.
The 251 admitted spellings therefore do NOT prove that the parameter gate passes.

`any Swift.Decoder` occurs as a parameter in 189 selected rows on 189 parents.
The script counts each outside spelling once per row: Foundation.Data occurs
in 22 rows and Foundation.UUID in 14, correcting the handoff's 18 and 13.
These are counts of spellings, not independently traced refusal causes.

## Downstream population, not predicted gains

The 802 parents join to 5,343 non-initializer rows: 4,657 refused and 686
accepted. The refused rows comprise 2,084 var, 1,545 func, 559 struct, 275 enum,
145 class, 29 subscript and 20 deinit rows. Of the 802 parents, 730 have no
accepted initializer; they carry 4,144 of the refused non-initializer rows.

No initializer has been unblocked by this record. Type declarations and
independent downstream refusals are included in that population; its size is
not a forecast of newly callable members. Foreign-extension scope remains an
escalated decision and is not needed for this enumeration.
