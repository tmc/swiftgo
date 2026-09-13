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
