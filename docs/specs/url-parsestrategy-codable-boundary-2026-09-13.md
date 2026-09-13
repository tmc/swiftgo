# URL.ParseStrategy Codable encoder boundary

The exact census identity is:

```text
Foundation.URL.ParseStrategy.encode(to: any Swift.Encoder)
```

The census refuses this receiver method as `receiver method is ambiguous or
unsupported`. A standalone `swiftc -emit-silgen` caller measures the direct
entry point:

```text
$s10Foundation3URLV13ParseStrategyV6encode2toys7Encoder_p_tKF
(@in_guaranteed any Swift.Encoder,
 @in_guaranteed URL.ParseStrategy) -> @error any Error
```

The encoder is a borrowed existential and the ParseStrategy receiver is a
borrowed resilient nested value. The call has throwing error transport and no
indirect value result. A Go binding would still need existential witness-table
acquisition and a measured representation and lifetime for ParseStrategy; the
absence of an output buffer does not make the receiver ABI safe.

A qualifying adapter needs a fixed encoder format, a Swift-owned encoder or
callback bridge, explicit error conversion, and controlled receiver storage.
Native tests must encode multiple strategies and component policies, compare
bytes with an independent Swift oracle, exercise malformed/error paths,
repeated calls, closed and foreign handles, and a receiver mutation that
substitutes a different strategy. Until those controls and the existential
bridge exist, this Codable row remains refused.
