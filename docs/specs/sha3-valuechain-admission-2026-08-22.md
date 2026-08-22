# SHA-3 value-chain admission, 2026-08-22

## Measurement

[PROVED] The configured CryptoKit generation, including its committed
value-chain and valid-sample inputs, reproduced the committed baseline exactly:
33 accepted and 489 refused. Adding `SHA3_256`, `SHA3_384`, and `SHA3_512` to
that input produced 42 accepted and 480 refused. The accepted-index diff is
nine gained, zero lost, and zero changed symbol lists among the 33 common
accepted declarations.

Each SHA-3 type gains exactly its initializer, `update(bufferPointer:)`, and
`finalize()`. This is the same declaration shape and the same already-shipping
VWT-sized value-chain mechanism as SHA-256/384/512; no new ABI route is added.
The counterfactual and its exact symbols are retained in
`sha3-valuechain-counterfactual-2026-08-22.json`.

## Execution proof

[PROVED] Before regeneration, `TestK4SHA3ValueChainsAreCommitted` went red by
nine assertions naming the missing identities. After regeneration it is green.

[PROVED] `TestK4SHA3AgreesWithGoAndSwift` calls all nine gained declarations.
For each of SHA3-256, SHA3-384, and SHA3-512 it constructs the hasher, performs
updates, finalizes, and reads the digest storage for the empty message,
single-update `abc`, three-update `abc`, and a one-mebibyte unevenly chunked
message. Every answer agrees with both Go's `crypto/sha3` implementation and a
freshly compiled Swift program using CryptoKit.

[PROVED] `TestK4SHA3DigestStorageUsesEachTypesVWT` checks each result against
the digest type's own VWT size and CryptoKit `byteCount`, including the
distinct 32-, 48-, and 64-byte cases. `TestK4SHA3PlansNameTheirOwnSymbols`
checks all 15 initializer, update, finalize, receiver-metadata, and
digest-metadata symbols and their call shapes. The finalize symbols were
derived from generated conformance and confirmed in `dyld_info -exports`; the
compiler names the concrete aliases `_256Digest`, `_384Digest`, and
`_512Digest`, not the SHA-2-style `Digest` suffix.

[PROVED] The targeted mutation tooth first runs the unmodified SHA-3 execution
gate green, then removes the SHA3-256 update call. The mutation is caught by a
digest assertion, not by a build error or a fault:

```
go test -tags swiftgenmutation -count=1 -timeout 90m ./swiftgen \
  -run '^TestK4SHA3MutationTeeth$' -v
```

## Result

[PROVED] CryptoKit is now frozen at 42 accepted and 480 refused declarations.
The former five-row `initializer is ambiguous or unsupported` bucket loses the
three SHA-3 initializers and falls to two, below the frozen histogram-head
threshold. Generated files were regenerated from the six-name value-chain
input; no generated file was hand-edited.
