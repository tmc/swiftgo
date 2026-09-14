# URLComponents encoding initializer boundary

`Foundation.URLComponents.init?(string:encodingInvalidCharacters:)` is now
admitted through an exact package opt-in. The default census remains unchanged;
this is a qualified package row, not a default census admission.

The resolved arm64e symbol is:

```text
$s10Foundation13URLComponentsV6string25encodingInvalidCharactersACSgSSh_SbtcfC
```

Native IR measures an indirect `sret` result containing
`Optional<URLComponents>`, followed by the two-word Swift `String` argument
and a Bool argument. The generated route uses the URLComponents metadata and
VWT to inspect the optional tag, copy a payload into owned storage, destroy the
optional, and return the owned value.

`TestURLComponentsEncodingFailableStringOwnership` covers both Bool values,
1,000 balanced calls per value, and a 256-result retained arm. It requires a
positive retained allocation signal while values are held, then closes every
value and requires live-block recovery to within eight blocks. The focused gate
passes on the pinned Foundation image.

The gate establishes optional-result ownership and lifetime behavior. It does
not claim a complete Swift differential for every malformed Unicode case; any
future expansion of the route must add those native expected-value controls,
plus explicit foreign/closed receiver and optional-tag mutation controls.
