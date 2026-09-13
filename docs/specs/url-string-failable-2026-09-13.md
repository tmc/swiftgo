# Foundation URL failable string initializer

`Foundation.URL.init?(string:)` is admitted as the first failable URL
initializer with a measured optional result. Its symbol is
`$s10Foundation3URLV6stringACSgSSh_tcfC`; the generated method is
`NewURLWithString`.

The native gate covers valid and invalid strings, distinct live values,
some/none result handling, 256 balanced ownership cycles, 256 intentionally
withheld closes followed by full recovery, 256 none results, and destroy-once
behavior. The generated Foundation census moves from 717/6019 to 718/6018.

The other failable URL and URLComponents initializers remain refused until
their own result representation and argument lowering have equivalent native
controls. Admission is not inferred from this identity.
