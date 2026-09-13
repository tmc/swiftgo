# Imported URL resource-value getters

`URLResourceValues.fileResourceType` and `.fileProtection` now return `OptionalString` containing the imported value's `rawValue`. They do not emit Go wrappers for URLFileResourceType or URLFileProtection. The core three-type URL census gains two getter declarations; supporting nominal coverage does not increase.

The native types are imported NSString newtypes, `So21NSURLFileResourceTypea` and `So23NSURLFileProtectionTypea`. Both getters return an owned optional object in x0; nil is a zero word. Native SIL and optimized assembly show the same sequence: call the getter with resource-value storage in x20, test x0 for zero, bridge the present NSString to an owned Swift.String, and release the imported object. The generated getter checks the payload metadata's size and stride are eight bytes, that it is nontrivial and has an extra inhabitant for nil, and uses its value witness table to destroy the imported result. It releases the separately owned Swift.String after copying its UTF-8 bytes into Go.

The getter symbols and Foundation's NSString-to-String bridge are resolved before use. Admission is restricted to those two named get-only properties with their exact imported optional types. Frozen, generic, class, static, async, throwing, extension, setter, addressor and foreign-module variants remain refused. This is a raw-value adaptation of a directly called Swift getter, not a claim that the imported nominal has general Go value support.

## Evidence

The native filesystem test compares a directory and a regular file against Swift. Both produce a non-nil fileResourceType; they differ between directory and regular. The regular file also produces a non-nil fileProtection. On this host its raw value is `NSURLFileProtectionCompleteUntilFirstUserAuthentication`; that observation is not hard-coded as the expected value. Default-constructed resource values supply nil for both getters. Returned Go strings remain usable after their resource-value wrapper closes.

Foundation may return immortal constant strings for these real filesystem values, so a missing release can be invisible to that test. Separate direct Swift-ABI factories return heap-backed instances of the same imported optional types, containing Unicode and embedded NUL. Those factories qualify the shared result decoder's ownership; they do not substitute for execution of the actual Foundation getter symbols. Both 256-read balanced loops leave zero malloc growth. Omitting the imported payload destroy or omitting Swift.String.Release independently grows the loop by 256 blocks. Forcing all results to nil causes explicit disagreement with Swift on the real filesystem cases.

The three iCloud getters—ubiquitousItemDownloadingStatus, ubiquitousSharedItemCurrentUserRole and ubiquitousSharedItemCurrentUserPermissions—now use the same native NSString-backed route with native nonnil factories. The gate observes the expected downloading-current, shared-owner, and shared-read-write raw values, nil on empty values, and zero malloc growth over 256 cycles per getter. Wrong-result, wrong-parent, setter, addressor, async, throwing, generic, foreign-module and release-removal mutants refuse or disagree as expected. The remaining iCloud error and sync-control properties still need their own object or environmental witnesses.

Reproduce the generator, filesystem differential, decoder ownership controls, boundary negatives and Examples:

```sh
TMPDIR="$HOME/tmp" go test ./swiftgen -run '^TestFoundationURLResourceNominalGetters$' -count=1 -v
```

This slice depends on the previously qualified URL.resourceValues(forKeys:) route and URLResourceKey Set builder. It introduces no new runtime C shim or public runtime helper.
