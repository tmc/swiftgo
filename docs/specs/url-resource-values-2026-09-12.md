# Applying URL resource values

The generated URL wrapper can pass a borrowed URLResourceValues to the mutating, throwing setResourceValues method. The argument remains owned by its wrapper after the call. Consuming and unknown ownership modifiers are refused by the argument-admission path in `swiftgen/valuechain.go`.

`swiftgen/bind_member.go` also admits Bool? setters. The generated parameter is OptionalBool: false, true, and none are encoded as 0, 1, and 2. Other optional setter types retain their existing refusal.

The implementation was recovered from the handed-off urlresourcekey worktree at 5308ed8 and reconciled with cd217e4. Current String-array and Int64?/UInt64? getter support is preserved. The ownership refusal was added during integration after a negative test showed that the handed-off path accepted consuming arguments.

## Runtime checks

`swiftgen/foundationurl_setter_darwin_test.go` compares six transitions for each of six URLResourceValues Bool? setters against a compiled Swift program. It completes 36 comparisons and six closed-value guards. The properties are isPackage, isUserImmutable, isHidden, hasHiddenExtension, isExcludedFromBackup, and ubiquitousItemIsExcludedFromSync. These checks measure changes to the resource-values object, not the filesystem effect of every property.

`swiftgen/foundationurlresourcevalues_teeth_darwin_test.go` applies isHidden to independently created files from Go and Swift. Eight observations include the kernel's hidden flag, preservation of the argument, the nil-field behavior, and an error for a missing path. Six mutations produce semantic failures: skipping the call, inverting the boolean, encoding nil as false, ignoring the error register, closing the borrowed argument, and passing another live value's address. A malformed address, build failure, and initialization panic are classified as unscreened. The final unmodified control passes.

`swiftgen/valuechain_admission_test.go` rejects consuming, __owned, and unknown argument ownership while accepting plain, borrowing, and __shared arguments. This is an admission test, not a measurement of consuming calls.

## Admission accounting

Regenerating `example/localefacts/internal/foundation` changes Foundation from 621 accepted / 6115 refused rows to 628 / 6108, with 6736 rows unchanged. The seven newly accepted declarations are setResourceValues and the six Bool? properties above. Accepted declaration rows are counted separately from unique identity strings.

This slice does not qualify throwing methods that return an owned value, optional String setters, resource-key sets, or the filesystem effects of the other five Bool? properties.
