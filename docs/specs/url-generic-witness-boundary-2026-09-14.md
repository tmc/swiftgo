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
