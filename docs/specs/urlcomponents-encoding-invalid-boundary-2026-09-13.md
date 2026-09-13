# URLComponents encoding-invalid-characters initializer boundary

The remaining URLComponents failable initializer was audited against the
MacOSX26.5 Foundation interface on 2026-09-13:

```text
Foundation.URLComponents.init?(string: Swift.String,
                               encodingInvalidCharacters: Swift.Bool)
```

The Foundation census refuses this exact identity because its failable result
representation is unmeasured. An independent `swiftc -emit-silgen` caller
confirms the direct symbol and convention:

```text
$s10Foundation13URLComponentsV6string25encodingInvalidCharactersACSgSSh_SbtcfC
(@guaranteed String, Bool, @thin URLComponents.Type)
    -> @out Optional<URLComponents>
```

The String is borrowed, the Bool is direct, and the resilient URLComponents
optional is returned indirectly. Symbol presence therefore does not qualify a
binding: the wrapper must acquire Optional<URLComponents>'s metadata and
destroy witness, distinguish `.some` from `.none`, and retain the payload after
the call.

The native behavior is independently observable: valid URLs return `.some`,
malformed input can return `.none`, and the Bool changes handling of invalid
characters. A qualifying implementation still needs both Bool values,
valid/invalid and Unicode inputs, 256 balanced calls, 256 retained results
with complete recovery, repeated `.none` results, and mutation controls that
replace the call with always-some or always-none. Closed and foreign library
guards must reject before entering the symbol. Until those all-zone controls
are present, this route remains a boundary; it is not admitted merely because
the existing generic optional-result mechanism works for another nominal.
