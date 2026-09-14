# Foundation URL failable string initializers

`Foundation.URL.init?(string:)` is admitted as the first failable URL
initializer with a measured optional result. Its symbol is
`$s10Foundation3URLV6stringACSgSSh_tcfC`; the generated method is
`NewURLWithString`.

The native gate covers valid and invalid strings, distinct live values,
some/none result handling, 256 balanced ownership cycles, 256 intentionally
withheld closes followed by full recovery, 256 none results, and destroy-once
behavior. The generated Foundation census moved from 717/6019 to 718/6018 for
the first slice.

`Foundation.URL.init?(string:encodingInvalidCharacters:)` is now admitted as
`NewURL`. Its symbol is
`$s10Foundation3URLV6string25encodingInvalidCharactersACSgSSh_SbtcfC`.
The second native gate covers both Bool values, invalid percent escapes,
Unicode and spacing, closed receivers and handles, 256 balanced constructions,
256 retained values with complete recovery, none results, and an always-none
mutation. With both opt-ins, the generated Foundation census is 722/6014.

`Foundation.URL.init?(string:relativeTo:)` is now admitted as
`NewURLWithStringRelativeTo`. Its native gate covers relative, absolute, and
nil-base cases, closed and foreign base guards, 256 balanced calls, 256
retained results with complete recovery, nil-base constructions, and semantic
mutations for the optional-base argument. With all three URL opt-ins, the generated Foundation census is 723/6013; the
two URLComponents string opt-ins raise the package total to 727/6009.

The other failable URL and URLComponents initializers remain refused until
their own result representation and argument lowering have equivalent native
controls. Admission is not inferred from either identity.
