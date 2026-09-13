# URLResourceValues.tagNames boundary

The SDK interface declares `URLResourceValues.tagNames` as
`[Swift.String]?` with a getter and setter. A native arm64 SIL probe records
the getter as

```text
(@in_guaranteed URLResourceValues) -> @owned Optional<Array<String>>
```

and the setter as

```text
(@owned Optional<Array<String>>, @inout URLResourceValues) -> ()
```

The getter therefore needs an owned `Array<String>` result reader and the
setter needs a Swift String-array builder whose ownership is transferred to
the callee. The optional must preserve `.none` versus `.some([])`, and String
elements must be copied through their value witnesses rather than treated as
fixed-width bytes.

The route is now qualified in the generated package. A 1,000-cycle getter/setter
ownership gate reports a malloc-zone delta of zero, and the child package covers
ordered Unicode and embedded-NUL values, nil versus empty, closed handles, and nil
receivers. Admission mutants for the module, parent, result, accessor shape, and
name all refuse as expected.
