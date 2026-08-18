# B3e — Swift variadics through Array (second attempt)

Date: 2026-08-15. Branch: main-pi-session. Base: 515146a (B3d). Tree clean at start.

## Verdict: RED — still blocked on B3c

B3e routes a Swift variadic parameter through the B3c Array path. **B3c has not
landed in this run.** Re-derived independently of the cf456c1 record:

- `swiftgen/shape.go:16-28` enumerates every shape kind: scalar, double, float,
  subword, tuple, struct, vector, enum, optional, string, dictionary, set.
  There is no `shapeArray`. [READ]
- `grep -n Array swiftgen/*.go` over non-test files matches exactly one line,
  `swiftgen/shape.go:293`, a comment in `splitDictionary`. There is no Array
  lowering and no Array emitter. [PROVED]
- The ledger at HEAD refuses every Array parameter, e.g.
  `swiftfixture..swiftarrayxSumInts:=[Swift.Int]#false->Swift.Int`. [READ]
- Variadics are refused one step earlier, by name, in
  `swiftinterface/swiftinterface.go:1497-1501` (`unmeasuredStdlibType`, reason
  `"variadic parameter"`), covering the single variadic fixture
  `swiftfixture..variadicSum:=Swift.Int...#false->Swift.Int`. [READ]

`swiftarray/` exists and is committed (`git ls-files swiftarray` lists five
files) and its tests pass, but it is only the runtime-side primitive layer:
`Header`, `ReadHeader`, `ElementPointer`, `Allocator.Allocate`. Nothing in
swiftgen consumes it. The generator-side Array shape B3c owed is absent. [PROVED]

Per the slice contract, this reports RED rather than reimplementing Array badly.
No Go source was changed. No new branch was added, so the five-step reachability
proof and the mutation teeth have no subject; claiming either would be false.

## What was measured against the compiler anyway

Fixture `~/tmp/b3e2/v.swift`, built `xcrun swiftc -O -emit-library -module-name vfix`.

### 1. The machine ABI is identical to a declared Array. [PROVED]

`xcrun swiftc -emit-ir`:

```
define swiftcc i64 @"$s4vfix11variadicSumyS2id_tF"(ptr %0)
define swiftcc i64 @"$s4vfix8arraySumySiSaySiGF"(ptr %0)
define swiftcc i64 @"$s4vfix12leadVariadicyS2i_SidtF"(i64 %0, ptr %1)
define swiftcc i64 @"$s4vfix9leadArrayyS2i_SaySiGtF"(i64 %0, ptr %1)
```

A variadic parameter is one pointer-sized Array argument in the integer register
file, in the position a declared `[T]` would occupy. Leading non-variadic
parameters are unaffected. There is no varargs machinery to model: B3e is
plumbing on top of B3c, not a new calling convention.

### 2. The mangling is NOT identical to Array. This is a real G1m gap. [PROVED]

`nm -gU libvfix.dylib`, demangled with `xcrun swift-demangle -compact`:

```
_$s4vfix11variadicSumyS2id_tF     vfix.variadicSum(Swift.Int...) -> Swift.Int
_$s4vfix8arraySumySiSaySiGF       vfix.arraySum([Swift.Int]) -> Swift.Int
_$s4vfix12leadVariadicyS2i_SidtF  vfix.leadVariadic(Swift.Int, Swift.Int...) -> Swift.Int
_$s4vfix9leadArrayyS2i_SaySiGtF   vfix.leadArray(Swift.Int, [Swift.Int]) -> Swift.Int
_$s4vfix11variadicStrySiSSd_tF    vfix.variadicStr(Swift.String...) -> Swift.Int
```

(The cf456c1 record printed `leadArray`'s demangling as `Swift.Int...`; that was
a transcription error. The correct demangling is `[Swift.Int]`, as above. The
mangled bytes it reported were right.)

A variadic parameter mangles as its **element** type carrying the variadic flag
`d`, not as `SaySiG`. `variadicSum`'s parameter list is `Sid_t` — `Si`, then `d`,
then the `_t` tuple terminator — while `arraySum`'s is the bare `SaySiG`. The
same `d` appears mid-tuple in `leadVariadic`: `S2i_Sidt`. It is per-parameter, not
per-function: `variadicStr` is `SSd_t`.

Consequence for G1m: `swiftmangle/symbol.go:362` maps `"Array" -> {"Sa", 1}`, and
a case-insensitive grep for `variadic` over non-test `swiftmangle/*.go` matches
zero lines. [PROVED] A B3e implementation cannot reuse the Array mangling; it must
emit the element type plus `d`, and must emit the `_t` terminator form even for a
single-parameter function. This is the one place where "a variadic is just an
Array" is false, and it is exactly the assumption the slice was told to test.

### 3. The empty call passes the empty-array singleton, not null. [PROVED]

```swift
public func addrV(_ xs: Int...) -> UInt { unsafeBitCast(xs, to: UInt.self) }
public func addrA(_ xs: [Int]) -> UInt { unsafeBitCast(xs, to: UInt.self) }
public func callEmptyV() -> UInt { addrV() }
public func callEmptyA() -> UInt { addrA([]) }
```

Driver output:

```
emptyV 8434670712
emptyA 8434670712
localEmpty 8434670712
```

All three are the same pointer: `addrV()` with no arguments, `addrA([])`, and an
empty `[Int]` built in the caller. An implementation that passes null or omits the
argument for an empty variadic call would pass every non-empty test and be wrong
here; the correct value is the same empty-storage singleton B3c must pin.

## Ledger

Unchanged. `swiftgen/testdata/swiftfixture.ledger.json`: total 317, accepted 130,
refused 187, before and after. No fixture declarations were added or removed.

## Gates, verbatim

```
$ go build ./...
exit=0
$ go vet -unsafeptr=false ./...
exit=0
$ gofmt -l cmd swiftgen swiftinterface swiftcall swiftruntime swiftmangle swiftarray swiftstring swiftui internal | wc -l
       0
$ go test -count=1 ./...
?   	github.com/tmc/swiftgo/cmd/swiftcensus	[no test files]
ok  	github.com/tmc/swiftgo/cmd/swiftgo	0.666s
?   	github.com/tmc/swiftgo/example/coreml	[no test files]
?   	github.com/tmc/swiftgo/example/cryptokit	[no test files]
?   	github.com/tmc/swiftgo/example/swiftuicounter	[no test files]
ok  	github.com/tmc/swiftgo/internal/census	1.466s
ok  	github.com/tmc/swiftgo/internal/cgofreeprobe	7.134s
ok  	github.com/tmc/swiftgo/internal/dl	1.291s
ok  	github.com/tmc/swiftgo/internal/objcblock	6.538s
ok  	github.com/tmc/swiftgo/internal/swiftuiprobe	1.744s
ok  	github.com/tmc/swiftgo/internal/swiftuiprobe/v2gen	1.513s
ok  	github.com/tmc/swiftgo/swiftarray	11.668s
ok  	github.com/tmc/swiftgo/swiftcall	35.736s
ok  	github.com/tmc/swiftgo/swiftgen	192.208s
ok  	github.com/tmc/swiftgo/swifthashed	13.149s
ok  	github.com/tmc/swiftgo/swiftinterface	4.468s
ok  	github.com/tmc/swiftgo/swiftmangle	41.825s
ok  	github.com/tmc/swiftgo/swiftruntime	28.855s
ok  	github.com/tmc/swiftgo/swiftstring	13.911s
ok  	github.com/tmc/swiftgo/swiftui	8.823s
EXIT=0
```

Anti-vacuity: `go test -count=1 -v -run 'B3' ./swiftgen/` shows PASS, not SKIP, for
TestB3aEnumPlan, TestB3aEnumRefusals, TestB3aEnumMutationTeeth, TestB3bStringPlan,
TestB3bStringRefusals, TestB3bStringMutationTeeth and TestB3dHashedPlan. [PROVED]

## What B3c must deliver before B3e can be attempted again

1. A `shapeArray` in `swiftgen/shape.go` admitting `[T]` for a measured element T,
   with the refusal for an unmeasured element by name.
2. Buffer construction, copy, take and destroy wired to `swiftarray`, including the
   empty-storage singleton.
3. The Array parameter refusals lifted in `swiftinterface`.

B3e then adds: dropping the `"variadic parameter"` refusal for a measured element,
routing the parameter to the Array shape, and a `d`-flag emitter in
`swiftmangle/symbol.go` — the one piece that is genuinely new, not shared with B3c.
