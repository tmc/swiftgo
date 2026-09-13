# URL.FormatStyle option Codable boundary

The four remaining nested Codable identities are:

```text
Foundation.URL.FormatStyle.ComponentDisplayOption.encode:to=any Swift.Encoder#false
Foundation.URL.FormatStyle.ComponentDisplayOption.init(from: any Swift.Decoder)
Foundation.URL.FormatStyle.HostDisplayOption.encode:to=any Swift.Encoder#false
Foundation.URL.FormatStyle.HostDisplayOption.init(from: any Swift.Decoder)
```

The two `encode(to:)` rows are refused as `receiver method is ambiguous or unsupported`. The two `init(from:)` rows are refused as `initializer is ambiguous or unsupported`.
The exact SIL conventions separate the existential and result directions:

```text
ComponentDisplayOption.encode:
  (@in_guaranteed any Encoder,
   @in_guaranteed ComponentDisplayOption) -> @error any Error
ComponentDisplayOption.init(from:):
  (@in any Decoder, @thin ComponentDisplayOption.Type)
    -> (@out ComponentDisplayOption, @error any Error)
HostDisplayOption.encode:
  (@in_guaranteed any Encoder,
   @in_guaranteed HostDisplayOption) -> @error any Error
HostDisplayOption.init(from:):
  (@in any Decoder, @thin HostDisplayOption.Type)
    -> (@out HostDisplayOption, @error any Error)
```

Native JSONEncoder/JSONDecoder controls round-tripped all three static
ComponentDisplayOption constructors, preserving their descriptions. They also
round-tripped HostDisplayOption `always` and `never`; the conditional host
option's description differed only in the order of its decoded requirement
Set, demonstrating that Codable semantics include unordered collection
normalization. A generated binding would need explicit Encoder/Decoder
existential transport, throwing error mapping, indirect resilient result
storage, and a policy for canonicalizing or comparing Set order.

These rows are separate from the owned-value description/hash refusals and
from the unmeasured Component and `omitWhen` constructors. No Go Codable
adapter is currently measured; the exact existential, error, and resilient
result controls are required before admission. No implementation is landed.

