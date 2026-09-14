# URL generic witness boundaries

The current Foundation census refuses these eight URL-family identities because
an unconstrained generic conformance witness is not acquired by the Go call
planner:

| Identity | Census reason |
| --- | --- |
| `Foundation.ext:URL.init(_: T.ParseInput, strategy: T)` | generic-runtime: conformance requirement T : Foundation.ParseStrategy; no witness table is acquired |
| `Foundation.ext:URL.appending:path=S#false:directoryHint=Foundation.URL.DirectoryHint#false->Foundation.URL` | generic-runtime: conformance requirement S : Swift.StringProtocol; no witness table is acquired |
| `Foundation.ext:URL.append:path=S#false:directoryHint=Foundation.URL.DirectoryHint#false` | generic-runtime: conformance requirement S : Swift.StringProtocol; no witness table is acquired |
| `Foundation.ext:URL.appending:component=S#false:directoryHint=Foundation.URL.DirectoryHint#false->Foundation.URL` | generic-runtime: conformance requirement S : Swift.StringProtocol; no witness table is acquired |
| `Foundation.ext:URL.append:component=S#false:directoryHint=Foundation.URL.DirectoryHint#false` | generic-runtime: conformance requirement S : Swift.StringProtocol; no witness table is acquired |
| `Foundation.ext:URL.appending:components=S...#false:directoryHint=Foundation.URL.DirectoryHint#false->Foundation.URL` | generic-runtime: conformance requirement S : Swift.StringProtocol; no witness table is acquired |
| `Foundation.ext:URL.append:components=S...#false:directoryHint=Foundation.URL.DirectoryHint#false` | generic-runtime: conformance requirement S : Swift.StringProtocol; no witness table is acquired |
| `Foundation.ext:URL.formatted:=F#false->F.FormatOutput` | generic-runtime: conformance requirement F : Foundation.FormatStyle; no witness table is acquired |

The pinned arm64e interface declares the six `StringProtocol` routes at lines
16459–16473. The `components` forms also use a variadic generic parameter, so a
future route needs both witness acquisition and pack lowering. `ParseStrategy`
and `FormatStyle` use different conformance protocols and must not be folded
into one adapter or one census reason.

A valid admission needs a measured witness-table convention for each protocol,
argument and result ownership for concrete and nontrivial conformers, and
native differential controls for Unicode and empty strings, directory hints,
variadic order, throwing parse failures, closed and foreign URL handles, and
repeated ownership cycles. A name-only opt-in would create an unmeasured generic
call plan, so all eight remain refused until those contracts are implemented.

## Current ABI audit

A current arm64e SILGen probe confirms that these are generic member entry
points, not specialized `String` functions. The symbols are:

| Identity family | Symbol | SILGen call shape |
| --- | --- | --- |
| `appending(path:)` | `$s10Foundation3URLV9appending4path13directoryHintACx_AC09DirectoryF0OtSyRzlF` | `(@in_guaranteed S, @in_guaranteed URL.DirectoryHint, @in_guaranteed URL) -> @out URL` |
| `append(path:)` | `$s10Foundation3URLV6append4path13directoryHintyx_AC09DirectoryF0OtSyRzlF` | `(@in_guaranteed S, @in_guaranteed URL.DirectoryHint, @inout URL) -> ()` |
| `appending(components:)` | `$s10Foundation3URLV9appending10components13directoryHintACxd_AC09DirectoryF0OtSyRzlF` | `(@guaranteed Array<S>, @in_guaranteed URL.DirectoryHint, @in_guaranteed URL) -> @out URL` |
| `append(components:)` | `$s10Foundation3URLV6append10components13directoryHintyxd_AC09DirectoryF0OtSyRzlF` | `(@guaranteed Array<S>, @in_guaranteed URL.DirectoryHint, @inout URL) -> ()` |

The caller assembly places the explicit `S` value (or the guaranteed
`Array<S>`) in `x0`, the `DirectoryHint` address in `x1`, the substituted
`S` metadata in `x2`, and the `StringProtocol` witness in `x3`; the URL
receiver is the special `self` register `x20`, and an owned `URL` result is
written through `x8`. The same ordering holds for both mutating and
nonmutating forms. This establishes the missing call convention, but it does
not qualify a Go binding.

The current generic binder only admits top-level functions: `substitutionsFor`
rejects declarations with `ParentType`, and its emitted plan has no receiver
self placement. Its substituted-value path also refuses `Swift.String` as an
indirect generic argument, while these members require an `@in_guaranteed S`
value. A URL-specific adapter would therefore need a member generic plan,
concrete String storage and keepalive rules, metadata and witness acquisition,
and the distinct `x20` receiver convention. The `components` pair additionally
needs a measured `Array<S>` parameter construction and destruction path; the
existing array measurements cover returned arrays and URLQueryItem arrays, not
an owned or guaranteed array of an unconstrained witness type.

### Concrete `String` substitution audit

Compiling a Swift caller that passes string literals to all six URL
`StringProtocol` members still emits references to the generic declarations.
SILGen does not produce a `String`-specialized entry point that a Go binding
could call instead:

```text
URL.appending<A>(path:directoryHint:)
URL.append<A>(path:directoryHint:)
URL.appending<A>(component:directoryHint:)
URL.append<A>(component:directoryHint:)
URL.appending<A>(components:directoryHint:)
URL.append<A>(components:directoryHint:)
```

The first four references have the convention
`(@in_guaranteed A, @in_guaranteed URL.DirectoryHint, @in_guaranteed URL)`
with either an indirect `URL` result or an `@inout URL` receiver. The final
two take `@guaranteed Array<A>`. In every case the SIL declaration retains
`A : StringProtocol`; the caller supplies the concrete `String` metadata and
witness at the generic call site. Passing `String` therefore proves only that
Swift can instantiate the generic route. It does not provide a concrete
symbol or remove the metadata, witness, receiver placement, and ownership
requirements from a Go binding.

This audit does not justify a `String`-only opt-in. A safe admission would
need a deliberately specialized adapter whose ABI is measured separately from
the generic declaration, plus the controls below. Until then all six remain
the exact generic-runtime refusals recorded above.

The four scalar path/component rows consequently remain a HOLD until those
routes have positive controls for `String` and a second conformer such as
`Substring`, Unicode and empty values, directory-hint branches, closed and
foreign receivers, mutation copyback, independent returned URLs, and repeated
lifetime cycles. The variadic pair requires those controls plus empty, one,
multiple, and ordering-preserving array cases. A witness-table lookup alone
would only move the first refusal and would leave the value and receiver ABI
unmeasured.
