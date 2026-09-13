# URLResourceValues Objective-C identifier boundary

`URLResourceValues.fileResourceIdentifier`, `volumeIdentifier`, and
`generationIdentifier` each return an optional Objective-C existential:

```
any NSCopying & NSSecureCoding & NSObjectProtocol
```

Their measured getter symbols return an indirect optional existential
container. The generator has no qualified representation for that container or
for its copy/coding/object lifetime. `fileSecurity` is a separate optional
`NSFileSecurity` class pointer with the same missing managed-object lifetime
path; `quarantineProperties` is another unsupported typed Foundation value.

These rows remain refused. A future adapter must define the Objective-C
existential/class wrapper, retain and release behavior, nil/non-nil and closed
receiver controls, and a concrete Go-facing value contract. A parsed symbol or
native nil/non-nil probe alone is not enough to admit the properties.
