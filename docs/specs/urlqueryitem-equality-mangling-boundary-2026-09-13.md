# URLQueryItem equality mangling boundary

The remaining operator row is exactly:

```text
Foundation.URLQueryItem.==:lhs=Foundation.URLQueryItem#false:rhs=Foundation.URLQueryItem#false->Swift.Bool
```

The census refusal is `name is not spellable as a Go identifier`. The
underlying symbol is:

```text
$s10Foundation12URLQueryItemV2eeoiySbAC_ACtFZ
```

SIL measures its direct convention as:

```text
(@in_guaranteed URLQueryItem,
 @in_guaranteed URLQueryItem,
 @thin URLQueryItem.Type) -> Bool
```

The payload itself is therefore measurable: the operator is a static method
with two borrowed resilient values, a URLQueryItem metatype, and a word-sized
Bool result. A native differential over equal name/value pairs, nil versus
empty values, different names, and Unicode plus embedded NUL values returned
`true, false, false, true` respectively.

This is a naming/mangling boundary rather than evidence that equality is
semantically unsafe. A narrow future adapter could expose `Equal` (or
`EqualURLQueryItem`) while retaining the generated wrapper's receiver library
and checking both handles belong to the same library. It would still need
closed and foreign-handle controls, borrowed argument lifetime checks, and a
negative symbol-target mutant. Adding a generic operator renaming rule would
be broader than this identity and could silently admit unrelated operators.

No implementation is landed in this slice because the current generator has
no identity-level operator naming contract or focused equality gate. The row
remains refused until that narrow contract and its controls are added.

