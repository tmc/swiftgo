# URLComponents setter and collection audit

This audit checked whether another URLComponents scalar or collection setter
can be admitted independently. There is no unqualified setter in that slice:
the concrete scalar routes are already covered by the text-setter gate, and
the only collection routes with a usable Go representation are already covered
by the query-array gate.

The scalar gate covers these 15 URLComponents declaration identities:

* `scheme`, `user`, `password`, `host`, `query`, and `fragment`;
* `percentEncodedUser`, `percentEncodedPassword`, `percentEncodedHost`,
  `encodedHost`, `percentEncodedQuery`, and `percentEncodedFragment`;
* `path`, `percentEncodedPath`, and `port`.

It exercises 110 native differential results across the rows, 18 closed
receiver guards, and a 60,000-cycle ownership witness. The rows include nil,
empty, Unicode, embedded NUL, heap-backed values, repeated transitions, and
valid percent-encoded values. The optional String setters use the native
optional representation; `port` uses the native optional integer
representation. This is evidence for the named identities, not a blanket
admission of all scalar setters.

The collection gate covers both
`URLComponents.queryItems.getter,setter` and
`URLComponents.percentEncodedQueryItems.getter,setter`. Each property has
seven native differential rows, six invalid-wrapper or closed-receiver guards,
and a 3,000-cycle ownership witness. The rows distinguish nil from an empty
array, preserve duplicate ordering, test optional item values, Unicode,
embedded NUL, and heap-backed strings, and verify that setters copy source
items while getters return independently owned wrappers. A deliberate array
leak is visible in malloc statistics and rejected setters remain balanced.

Fresh runs on the installed macOS arm64 SDK at this revision passed:

```text
TestFoundationURLTextSetters: 110 comparisons, 18 closed guards
TestFoundationURLQueryArray: 7 rows and 6 guards for each collection property
```

The remaining URLComponents gaps are therefore outside this setter lane:
eight `rangeOf*` getters return `Optional<Range<String.Index>>`, three
failable initializers need optional-result support, and the extension
conformance members enter Mirror, metatype, Objective-C bridging, or Codable
mechanisms. The range boundary is recorded in
`docs/specs/urlcomponents-range-boundary-2026-09-13.md`; the failable URL
initializer boundary is recorded in
`docs/specs/urlcomponents-url-optional-result-2026-09-12.md`. Advancing those
requires a String.Index-aware result adapter, optional resilient-value-result
support, or separate conformance mechanisms respectively. No additional
scalar or collection setter should be claimed from this audit.

Coordination note: this closes duplicate setter implementation work, not
symbol-level reconciliation. Per-type bridge identities, exact census reasons,
and ABI evidence may still extend an existing boundary spec. A HOLD on a
duplicate route must not be read as a ban on that refinement work.

## Current setter census and the next property shape

A fresh inspection of the pinned arm64e Foundation interface confirms that the
15 scalar properties above are the complete URLComponents setter set. Their
setter symbols are ordinary resilient-struct accessors, for example
`$s10Foundation13URLComponentsV4schemeSSSgvs`,
`$s10Foundation13URLComponentsV4portSiSgvs`, and
`$s10Foundation13URLComponentsV4pathSSvs`; the remaining scalar names follow
the same `...SSSgvs` or `...SSvs` convention. The two collection setters are
`$s10Foundation13URLComponentsV10queryItemsSayAA12URLQueryItemVGSgvs` and
`$s10Foundation13URLComponentsV24percentEncodedQueryItemsSayAA12URLQueryItemVGSgvs`.
The current census has no refused URLComponents setter identity outside these
already admitted scalar and collection rows.

The closest additional property shape is the read-only
`Foundation.URLComponents.string.getter`, with symbol
`$s10Foundation13URLComponentsV6stringSSSgvg` and ABI
`(@in_guaranteed URLComponents) -> @owned Optional<String>`. It is already
accepted and generated; the description gate includes native differential
rows for nil, empty, Unicode, embedded NUL, and long heap-backed strings.
Those controls also exercise a closed receiver and repeated owned-result
release. It therefore provides a concrete Optional<String> lifetime template,
but it is not a new setter admission. The remaining refused URLComponents
identities are the eight `Range<String.Index>` getters, the three failable
initializers, and the extension-conformance members listed above. Adding a
setter route beyond the admitted set would require inventing a new value shape,
not measuring an unqualified URLComponents accessor.
