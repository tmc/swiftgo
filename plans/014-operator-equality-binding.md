# 014 — Bind `==`: spell operator names, admit a plain resilient-struct parameter

## Executor instructions

Read this plan fully before starting. Honor the STOP conditions. Update your
row in `plans/README.md` when done.

Every excerpt below is cited `file:line` against **`b379dee`**. Before you
start, drift-check each citation:

- **Line moved, content unchanged** → drift. Re-derive the line with `grep -n`
  and keep going; note the new number in your row.
- **Line content changed** → **STOP.** The measurement this plan rests on may
  no longer hold. Re-measure before writing code.

This plan touches `swiftgen/` refusal strings. Read
`plans/README.md`'s repo-wide rules and the note under *Test plan* about the
five pinned consumers before you change any diagnostic text.

**Ownership.** Session `CA109D97` owns the Foundation URL family (URL,
URLComponents, URLResourceValues) as of 2026-09-12 and landed `9a7c0e2`,
`7a55cfa`, `e590252`, `7f7bc4a`, `b379dee`. `==` is *on* URL, but the work in
this plan is `swiftgen`/`swiftmangle` plumbing, not URL surface. **Coordinate
with `CA109D97` before starting**; do not land URL-family generated output
without them.

## Status

| | |
|---|---|
| Priority | **P3** — low value as a feature, high value as plumbing |
| Status | DONE — bounded Foundation URL and URLComponents operators are implemented and qualified; the general resilient-struct parameter expansion remains intentionally out of scope. |
| Effort | M |
| Risk | Low-to-moderate. Two refusal strings move (five pinned consumers). |
| Depends on | `7a55cfa` (the `@in_guaranteed` argument word), landed |

## Why this matters

The feature is small: `URL == URL` in Go. The *plumbing* is the point.

At the original baseline two things blocked it, and neither was about equality:

1. **Operator names have no Go spelling.** `goIdentifier`
   (`swiftgen/plan.go:144`) rejects any name with a non-letter rune, so `==`
   is refused before its shape is ever examined. The refusal is emitted at five
   sites (below) and classified by `cmd/sdkcensus/classify.go:430`.
2. **A plain resilient-struct value parameter is not admitted.** `7a55cfa`
   measured and now emits the `@in_guaranteed` argument word, but admission is
   scoped to an Optional of the receiver's own type. The reason is recorded at
   `swiftgen/bind_member.go:532`:

   > Only the Optional is admitted. A plain URL parameter is @in_guaranteed too
   > and is the same one address word, but Go spells both `*URL`, so admitting
   > both would need the optionality carried beside the type string; **no
   > Foundation.URL member binds on the plain shape alone**, so it is not
   > admitted here.

`==` is the counterexample to that last clause. It is a member that binds on
the plain shape alone — and it is the *only* shape on URL's surface that
isolates exactly one new mechanism:

- no receiver (it is `static`, `@thin URL.Type` costs no register)
- no metatype accessor call
- no indirect result (the result is `Swift.Bool`, one word)
- borrowed, so no ownership transfer and no double-destroy question
- both parameters are the same already-bound type

Every other consumer of the same plumbing stacks a second unmeasured fact on
top of it: `init(fileURLWithPath:relativeTo:)` adds an indirect `@out` result,
`setResourceValues` adds throwing, `writeBookmarkData` adds both plus `Data`.
So `==` is the cheapest place to retire "optionality carried beside the type
string", and that is what makes a low-value feature worth doing.

### Scale

Measured at `b379dee`, `go run ./cmd/sdkcensus -only Foundation -detail …`:

| | count |
|---|---|
| Foundation declarations | 6736 |
| accepted | 668 |
| refused `name is not spellable as a Go identifier` | **116** |
| …of which `name == "=="` | **103**, across **103 distinct parent types** |
| …parent kinds | 81 struct, 19 enum, 3 unrecorded |
| other operator names refused | `+` ×4, `+=` ×4, `>` ×2, `-`, `-=`, `>=` |

So the naming half alone is 116 rows, and the argument half unblocks the
"resilient struct as a parameter" family beyond it. Neither number is the
reason to do this; they are the reason it is not wasted.

## Current state

### The declaration

Interface `arm64e-apple-macos.swiftinterface` (MacOSX26.5.sdk):

```
16249:public struct URL : Swift.Equatable, Swift.Sendable, Swift.Hashable {
16450:  public static func == (lhs: Foundation.URL, rhs: Foundation.URL) -> Swift.Bool
```

`URL` carries **no `@frozen`** — it is resilient. Line 16450 carries no
attributes: not `@inlinable`, not `@_alwaysEmitIntoClient`, so an ABI symbol
exists. `$s10Foundation3URLV2eeoiySbAC_ACtFZ` is exported in `Foundation.tbd`.

Census row at `b379dee`:

```json
{"identity":"Foundation.URL.==:lhs=Foundation.URL#false:rhs=Foundation.URL#false->Swift.Bool",
 "name":"==","kind":"func","reason":"name is not spellable as a Go identifier",
 "params":[{"type":"Foundation.URL"},{"type":"Foundation.URL"}],
 "results":["Swift.Bool"],"static":true,"parent_type":"URL",
 "parent_kind":"struct","scope":"type","receiver_bound":true}
```

Note `receiver_bound: true` reports that the RECEIVER TYPE is bindable, not
that the member binds. The signal for "refused" is the presence of a `reason`
key, not this field.

### The convention (measured, `swiftc -emit-sil -O -enable-library-evolution`)

```
sil @$s10Foundation3URLV2eeoiySbAC_ACtFZ :
  $@convention(method) (@in_guaranteed URL, @in_guaranteed URL, @thin URL.Type) -> Bool
```

Indirect and **borrowed**. `@thin` metatype has no runtime representation.
swiftc's own caller at `-O`, for

```swift
@inline(never) public func cmp(_ a: URL, _ b: URL) -> Bool { return a == b }
```

compiles to a bare tail-branch `b _$s10Foundation3URLV2eeoiySbAC_ACtFZ` — **no
retain/release, no metatype load**.

Call shape needed: `x0 = &lhs`, `x1 = &rhs`, read `w0 & 1`.

### What already exists

The address-word argument, emitted by `7a55cfa` at
`swiftgen/emit_receiver.go:372`:

```go
fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(uintptr(%s)))\n", name)
```

and in shipped generated output, `example/localefacts/internal/foundation/foundation.gen.go`:

```go
args = append(args, swiftcall.Int(uintptr(a0.value.Pointer())))
result, err := planURLSetResourceValues.Execute(v.lib.symURLSetResourceValues, uintptr(v.value.Pointer()), 0, args)
```

The ownership model, `swiftgen/ownership.go:55` `paramOwnershipReason`: plain,
`borrowing` and `__shared` return `""` (admitted); `__owned`/`consuming` are
refused as `@in`. `==`'s parameters carry no modifier, so they are already
admitted by this gate.

The call surface, `swiftcall/plan_execute_darwin_arm64.go:28`:

```go
func (p Plan) Execute(fn, self, resultPtr uintptr, args []Arg, hidden ...uintptr) (Result, error)
```

Self is placed only when `p.Self == SelfPointer || p.Self == SelfMetatype`, so
a static with a `@thin` metatype needs neither.

`example/localefacts/internal/foundation/foundation.gen.go:26783` (`IsFileURL`)
already proves swiftgo passes a URL buffer ADDRESS into a call. **`==` needs
strictly less machinery than `IsFileURL`**: no self register, no metatype
accessor, no indirect result.

### What blocks it

`swiftgen/plan.go:144`:

```go
func goIdentifier(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		if r == '_' || unicode.IsLetter(r) || (i > 0 && unicode.IsDigit(r)) {
			continue
		}
		return false
	}
	return true
}
```

Emitters of `"name is not spellable as a Go identifier"` — **five sites**:

| file:line |
|---|
| `swiftgen/async.go:236` |
| `swiftgen/async.go:384` |
| `swiftgen/bind.go:79` |
| `swiftgen/generic.go:188` |
| `swiftgen/static.go:137` |

Classified by `cmd/sdkcensus/classify.go:430`:

```go
{Mechanism: "go-naming", All: []string{"name is not spellable as a Go identifier"}, Not: nil, Pattern: `^name is not spellable as a Go identifier$`},
```

The argument-admission gate, `swiftgen/bind_member.go:536`
`receiverSelfOptionalParamType` — admits `T?` where `T` is the receiver's own
nominal, and nothing else.

### Semantics — the oracle that matters

`==` on URL is **NOT** `absoluteString` equality. Measured on this host:

```
rel.absoluteString = http://a/b ; abs.absoluteString = http://a/b
absoluteString equal? true
URL == ?            false
hashValue equal?    false
```

where `rel = URL(string: "b", relativeTo: URL(string: "http://a/")!)` and
`abs = URL(string: "http://a/b")`.

This pair is the differential oracle. An implementation that compares
`absoluteString` — the obvious wrong shortcut — passes every naive test and
fails exactly here. `hashValue` is already bound and already distinguishes the
pair, and the landed URL/URLComponents equality gates now exercise that distinction.

## Commands you will need

```bash
cd /Volumes/tmc/go/src/github.com/tmc/swiftgo
export SWIFTUI_SIBLING_REPO=/Volumes/tmc/go/src/github.com/tmc/swiftui

# census (≈100s), detail rows are the JSONL, stdout is only the summary
go run ./cmd/sdkcensus -only Foundation -detail ~/tmp/claude-tmp/detail.jsonl

# the two slow gates that see a refusal-string change
go test ./cmd/sdkcensus/    # ≈100s, TestPartitionCoversTheCensus
go test ./swiftgen/         # ≈184s

# the tagged teeth a bare run skips
go test -tags swiftgenmutation -timeout 9000s ./swiftgen/
```

Note `docs/specs` is hidden by `.git/info/exclude`; staging a record there
needs `git add -f`.

## Scope

**In scope**

- An operator-name → Go-identifier mapping, and admitting it at the binding
  sites that currently refuse by name.
- Carrying optionality beside the parameter type string so a plain
  resilient-struct value parameter can be admitted distinctly from `T?`.
- Binding `Foundation.URL.==` on the struct convention, with a differential
  arm using the relative-vs-absolute pair.
- A dated record under `docs/specs/`.

**Out of scope**

- The 19 **enum** `==` rows. See STOP conditions.
- Every other operator (`+`, `+=`, `>`, `-`, `-=`, `>=` — 13 rows). The
  mapping may cover them; binding them is separate work with separate
  conventions (`+=` is `inout`).
- A Go `Equal`-shaped API contract. See *Maintenance notes*.
- The other 102 `==` types. This plan binds one and leaves the mechanism
  general; sweeping is a follow-on.

## Git workflow

Branch from `main` at or after `b379dee`. Stage atomic changes and **stop —
the operator commits** (`plans/README.md`). Never `git push`; never tag.
Do not run `git clean` in this tree.

## Steps

**Step 0 — drift check and route confirmation.**
Re-derive every `file:line` above. Then confirm which of the five emitters
actually fires for `Foundation.URL.==`. It is a `static func` with
`parent_type: "URL"` and `scope: "type"`; `swiftgen/static.go:137` and
`swiftgen/bind.go:79` are both plausible. Determine it by instrumentation or by
reading the routing in `swiftgen/bind.go:66-80`, not by assumption. Record the
answer. **Everything downstream depends on editing the right site.**

**Step 1 — measure the enum convention, before any code.**
Pick one of the 19 enum-parent `==` rows and read its SIL. The struct row is
indirect (`@in_guaranteed`); a loadable enum's `==` is expected to pass
**directly**, which is a different placement. Record both. If they differ,
this plan binds the struct family only and the enum family becomes a named
follow-on — do not generalize the mapping across both on one measurement.

**Step 2 — operator name mapping.**
Add a mapping from Swift operator spellings to Go method names (`==` →
`Equals`, or whatever the record settles). Keep it a closed table, not a
transliteration scheme: an unmapped operator must stay refused with its
existing reason, unchanged. Apply it only at the site Step 0 identified;
leave the other four emitters alone in this plan.

**Step 3 — carry optionality beside the parameter type.**
Extend the parameter type representation so `URL` and `URL?` are
distinguishable after lowering (today both would render `*URL`). Admit a plain
resilient-struct value parameter whose nominal is a bound type. This is the
plumbing the plan exists for. Update the comment at
`swiftgen/bind_member.go:532` — its stated justification ("no Foundation.URL
member binds on the plain shape alone") is retired by this step and must not
be left standing as a false record.

**Step 4 — bind `Foundation.URL.==`.**
No self register, no metatype, no indirect result. Two address words, read
`w0 & 1`.

**Step 5 — differential arm.**
Assert the relative-vs-absolute pair: same `absoluteString`, `==` false. A
test that only compares two identical URLs does not discriminate and does not
count.

**Step 6 — regenerate and record.**
Regenerate the committed generated packages (both of them — a generator change
that misses `internal/cryptokit` leaves the drift gate red). Write the dated
record under `docs/specs/`.

## Test plan

1. `go test ./swiftgen/` — full package, not `-run`-filtered. A `-run`
   non-match exits 0 and prints PASS.
2. `go test ./cmd/sdkcensus/` — full package. `TestPartitionCoversTheCensus`
   is one of only two gates that sees a refusal-string change.
3. `go test -tags swiftgenmutation -timeout 9000s ./swiftgen/` — the tagged
   teeth. A bare run skips 94 tests. **No agent has yet observed this run to
   completion; budget for that.**
4. Generated-package drift gate, after regenerating both packages.
5. Census delta: accepted should rise by exactly the rows you intended. Record
   before/after.

**Refusal-string trap.** If Step 2 or 3 changes any diagnostic text, five
consumers must move together: `cmd/sdkcensus/classify.go` (anchored regex, not
substring), `cmd/sdkcensus/testdata/classifier-controls-v1.json` (sha256-pinned
— repair by adding `classifier-control<N>-v2.json` with its own hash wired into
`refusalControls`, leaving the negative unchanged), `swiftgen/enum_plan_darwin_test.go`,
`swiftgen/testdata/swiftfixture.ledger.json` (histogram AND declaration row),
and the three generated packages' `conformance.json`. Every fast gate stays
green while this is broken. Do NOT widen a rule to accept both old and new
wording.

## Done criteria

1. `Foundation.URL.==` is accepted in the census and executes against Swift.
2. The differential arm asserts the relative-vs-absolute pair and would fail an
   `absoluteString`-comparing implementation. Verify by injecting that
   implementation into a disposable copy and observing the failure — a green
   test proves nothing unless the setup could have shown the failure.
3. A plain resilient-struct value parameter is admitted generally, not by a
   `URL`-shaped special case.
4. `swiftgen/bind_member.go:532`'s comment no longer asserts the retired claim.
5. All five test-plan runs green, including the tagged run to completion.
6. Census accepted-count delta recorded with before/after numbers.
7. A dated `docs/specs/` record exists.

## STOP conditions

- **The enum convention differs from the struct one (expected).** Step 1's
  measurement covers `URL` only; the SIL for the struct family was read for
  that one type. Binding the 19 enum rows on a struct measurement is exactly
  the class of error this repo refuses by name elsewhere. STOP and split.
- **Any `@in`/`consuming` parameter appears in scope.** `swiftgen/ownership.go:44`
  models `@in_guaranteed` only, and a double destroy "is measured to present as
  a crash and never as a count" — no gate catches it after the fact. Refuse
  before the fact.
- **A cited line's CONTENT changed.** Re-measure.
- **The generated-package drift gate is red after Step 6.** Do not proceed to
  a record.
- **Admission grows beyond the intended rows.** If the census accepted-count
  rises by more than the rows Step 4 names, something generalized further than
  measured. Find out what before landing.

## Maintenance notes

**The Go shape is unresolved, deliberately.** Every swiftgo binding returns
`(T, error)`, so neither

```go
func (v *URL) Equals(other *URL) (bool, error)
func URLEquals(a, b *URL) (bool, error)
```

is a drop-in for `slices.EqualFunc` or `cmp.Equal`, which want
`func(E, E) bool`. `==` is *shaped* like a Go comparator and is not one. This
plan does not settle that; it binds the call and leaves the ergonomic question
to the operator. Do not invent a panicking `MustEqual` variant to close the gap
— "no panics in APIs" is a standing repo rule.

**The reason string is misleading in both directions.** "name is not spellable
as a Go identifier" is true of `==` and says nothing about why it is hard;
meanwhile it attaches to 13 rows whose real blocker is convention, not naming.
If Step 2 lands, the remaining refusals should say what actually blocks them.

**This does not make URL comparable in Go's sense.** `URL` wraps a pointer;
Go's `==` on `*URL` compares addresses. Binding Swift's `==` adds a method, not
an operator.
