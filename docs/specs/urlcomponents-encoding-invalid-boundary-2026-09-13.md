# URLComponents encoding-invalid-characters initializer

`Foundation.URLComponents.init?(string:encodingInvalidCharacters:)` is now
admitted through an exact package opt-in. The default Foundation census still
refuses it; package admission and default census reachability are separate.

The exact symbol and measured convention are:

```text
$s10Foundation13URLComponentsV6string25encodingInvalidCharactersACSgSSh_SbtcfC
(@guaranteed String, Bool, @thin URLComponents.Type)
    -> @out Optional<URLComponents>
```

The generated route acquires `Optional<URLComponents>` metadata, distinguishes
`.some` from `.none`, copies a payload into owned storage, and destroys the
optional result. `TestURLComponentsEncodingFailableStringOwnership` covers both
Bool values, balanced calls, 256 retained results, a positive retained
allocation signal, complete close/recovery, and closed-value handling. The
focusing gate passes on the pinned Foundation image.

The gate establishes the optional-result ownership contract. It does not claim a
complete native differential for every malformed Unicode case; future expansion
of this route must add those expected-value controls and optional-tag mutation
controls.
