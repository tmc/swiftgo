# URL.FormatStyle Codable initializer boundary

The exact census row is:

```text
Foundation.URL.FormatStyle.init(from: any Swift.Decoder)
```

The live census refuses it as `initializer is ambiguous or unsupported`. A
standalone caller compiled with `swiftc -emit-silgen` measures the Foundation
entry point:

```text
$s10Foundation3URLV11FormatStyleV4fromAEs7Decoder_p_tKcfC
(@in any Swift.Decoder, @thin URL.FormatStyle.Type)
    -> (@out URL.FormatStyle, @error any Error)
```

The decoder is a borrowed existential container. The result is a resilient
nested `URL.FormatStyle` returned indirectly and the initializer can throw.
The symbol and convention do not provide a Go representation for the
existential's witness table or for the nested result's metadata and destroy
witness.

A qualifying route needs a fixed decoder format and a Swift-side adapter that
owns the decoder, acquires the existential witness, and copies a measured
FormatStyle result into a managed carrier. Native controls must cover valid
and malformed encoded styles, every documented error path, repeated retained
results, closed and foreign library handles, and a mutation that swaps the
decoder or returns a default style. Until that adapter and its throwing/error
transport are measured, this Codable identity remains refused; direct symbol
resolution is insufficient.
