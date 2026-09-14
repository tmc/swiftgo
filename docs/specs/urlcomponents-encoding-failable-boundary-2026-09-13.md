# URLComponents encoding initializer boundary

`Foundation.URLComponents.init?(string:encodingInvalidCharacters:)` remains
refused in the current census as an unmeasured failable return.

The resolved arm64e symbol is:

```
$s10Foundation13URLComponentsV6string25encodingInvalidCharactersACSgSSh_SbtcfC
```

Native IR measures an indirect `sret` result containing
`Optional<URLComponents>`, followed by the two-word Swift `String` argument
and a Bool argument. The result is a resilient value with an optional tag;
it is not safe to reuse URL's optional result route without a dedicated
URLComponents metadata/VWT and destruction gate.

An isolated prototype exercised valid/invalid and encoding rows, closed
result reads, and an always-none mutant. Its default malloc-zone cycles
returned to baseline, but the parallel `components_failable` measurement on
the same ABI retained 256 blocks after close. Because the allocator scope and
retained-result discrepancy were not reconciled, the route is not qualified.

Admission requires one generated package with native differential rows for
some/none, encoded invalid characters, post-source-close result reads,
foreign/closed controls, repeated some/none cycles, a held-result recovery
control, and mutants for the optional tag/payload, String words, and result
VWT metadata. The allocation gate must use the same all-zone accounting as
the retained-result control and state its scope explicitly.
