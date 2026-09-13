# URLResourceValues setter boundaries

The remaining URLResourceValues setters are not scalar setter routes:

* `fileSecurity` is `Foundation.NSFileSecurity?`, an Objective-C imported
  class optional.
* `quarantineProperties` is `[Swift.String : Any]?`, an optional dictionary
  whose values are existential `Any`.

Both accessors have real native symbols on the installed arm64e SDK. A
`swiftc -O -emit-silgen` probe records these exact conventions:

```
Foundation.URLResourceValues.fileSecurity.getter
  (@in_guaranteed URLResourceValues) -> @owned Optional<NSFileSecurity>
Foundation.URLResourceValues.fileSecurity.setter
  (@owned Optional<NSFileSecurity>, @inout URLResourceValues) -> ()
Foundation.URLResourceValues.quarantineProperties.getter
  (@in_guaranteed URLResourceValues) -> @owned Optional<Dictionary<String, Any>>
Foundation.URLResourceValues.quarantineProperties.setter
  (@owned Optional<Dictionary<String, Any>>, @inout URLResourceValues) -> ()
```

The native semantic control is executable on the same SDK. A fresh
`URLResourceValues` answers nil for both properties; assigning a fresh
`NSFileSecurity()` answers nonnil and assigning nil restores nil. A dictionary
with `"k": "v"` round-trips the value, and assigning nil restores nil. These
rows establish the property behavior but do not establish a Go lowering.

The generated package keeps all four declaration identities refused. This is
intentional. `NSFileSecurity` is imported from Objective-C and has no parsed
Swift declaration from which the generator can construct an owned Go wrapper;
the dictionary additionally requires retaining and releasing arbitrary
existential values. Passing the optional class as a raw pointer would omit the
owned result and setter transfer contract. Treating the dictionary as a string
or JSON value would be an adapter API with different semantics. Neither is a
direct ABI binding.

To qualify `fileSecurity`, a future adapter must expose an explicit owned
Objective-C object handle, a measured `alloc/init` or native factory, retain
and release controls, nil and nonnil differential rows, foreign and closed
handle guards, and a 1,000-cycle lifetime control. To qualify
`quarantineProperties`, it must first define a supported value domain for
`Any`, then measure dictionary buffer and existential ownership on both getter
and consuming setter paths. Until those witnesses exist, these refusals are
the correct direct-ABI boundary.
