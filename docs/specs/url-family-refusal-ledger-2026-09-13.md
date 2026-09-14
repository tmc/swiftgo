# Foundation URL-family refusal ledger

Generated from `conformance.json` at Foundation census 728 accepted / 6008 refused / 6736 total. This ledger records each tracked URL-family refusal by exact identity and current census reason; it does not imply that any row is runtime-qualified.

Tracked rows: 180

Async iterator audit (2026-09-14): the exact row
`Foundation.URL.AsyncBytes.AsyncIterator.next->Swift.UInt8?` has a native
SIL shape of `@async (@inout URL.AsyncBytes.AsyncIterator) ->
(Optional<UInt8>, @error any Error)`. The recorded census reason is
`frozen receiver`; the receiver detail also records inheritance/conformance.
This row remains refused because the current async runtime has no measured
iterator writeback across suspension, optional-result decoding, or cancellation
continuation. The row is therefore documented as a refusal, not treated as a
runtime-qualified async capability.

| Identity | Census reason |
| --- | --- |
| `Foundation.URL.AsyncBytes` | not a function; only functions are bound |
| `Foundation.URL.AsyncBytes.AsyncIterator` | not a function; only functions are bound |
| `Foundation.URL.AsyncBytes.AsyncIterator.buffer.getter` | unsupported property type |
| `Foundation.URL.AsyncBytes.AsyncIterator.next->Swift.UInt8?` | frozen receiver |
| `Foundation.URL.AsyncBytes.makeAsyncIterator->Foundation.URL.AsyncBytes.AsyncIterator` | receiver method is ambiguous or unsupported |
| `Foundation.URL.DirectoryHint` | not a function; only functions are bound |
| `Foundation.URL.DirectoryHint.==:a=Foundation.URL.DirectoryHint#false:b=Foundation.URL.DirectoryHint#false->Swift.Bool` | name is not spellable as a Go identifier |
| `Foundation.URL.DirectoryHint.hash:into=Swift.Hasher#true` | receiver parent is not a resilient struct |
| `Foundation.URL.DirectoryHint.hashValue.getter` | property accessor is unresolved or unsupported |
| `Foundation.URL.FormatStyle` | not a function; only functions are bound |
| `Foundation.URL.FormatStyle.==:a=Foundation.URL.FormatStyle#false:b=Foundation.URL.FormatStyle#false->Swift.Bool` | name is not spellable as a Go identifier |
| `Foundation.URL.FormatStyle.Component` | not a function; only functions are bound |
| `Foundation.URL.FormatStyle.Component.description.getter` | property accessor is unresolved or unsupported |
| `Foundation.URL.FormatStyle.Component.init?(rawValue: Swift.Int)` | receiver parent is not a resilient struct |
| `Foundation.URL.FormatStyle.Component.rawValue.getter` | property accessor is unresolved or unsupported |
| `Foundation.URL.FormatStyle.ComponentDisplayOption` | not a function; only functions are bound |
| `Foundation.URL.FormatStyle.ComponentDisplayOption.==:a=Foundation.URL.FormatStyle.ComponentDisplayOption#false:b=Foundation.URL.FormatStyle.ComponentDisplayOption#false->Swift.Bool` | name is not spellable as a Go identifier |
| `Foundation.URL.FormatStyle.ComponentDisplayOption.description.getter` | owned value property: the parent declares 1 initializer(s) the receiver path refused, and only an init-less struct's getters are read on an owned value |
| `Foundation.URL.FormatStyle.ComponentDisplayOption.displayWhen:=Foundation.URL.FormatStyle.Component#false:matches=Swift.Set<Swift.String>#false->Foundation.URL.FormatStyle.ComponentDisplayOption` | parameter 0 has type "Foundation.URL.FormatStyle.Component": type "Foundation.URL.FormatStyle.Component" has no measured Go lowering |
| `Foundation.URL.FormatStyle.ComponentDisplayOption.encode:to=any Swift.Encoder#false` | receiver method is ambiguous or unsupported |
| `Foundation.URL.FormatStyle.ComponentDisplayOption.hash:into=Swift.Hasher#true` | receiver method with an inout parameter; the receiver wrapper takes values, not caller storage |
| `Foundation.URL.FormatStyle.ComponentDisplayOption.hashValue.getter` | owned value property: the parent declares 1 initializer(s) the receiver path refused, and only an init-less struct's getters are read on an owned value |
| `Foundation.URL.FormatStyle.ComponentDisplayOption.init(from: any Swift.Decoder)` | initializer is ambiguous or unsupported |
| `Foundation.URL.FormatStyle.ComponentDisplayOption.omitWhen:=Foundation.URL.FormatStyle.Component#false:matches=Swift.Set<Swift.String>#false->Foundation.URL.FormatStyle.ComponentDisplayOption` | parameter 0 has type "Foundation.URL.FormatStyle.Component": type "Foundation.URL.FormatStyle.Component" has no measured Go lowering |
| `Foundation.URL.FormatStyle.HostDisplayOption` | not a function; only functions are bound |
| `Foundation.URL.FormatStyle.HostDisplayOption.==:a=Foundation.URL.FormatStyle.HostDisplayOption#false:b=Foundation.URL.FormatStyle.HostDisplayOption#false->Swift.Bool` | name is not spellable as a Go identifier |
| `Foundation.URL.FormatStyle.HostDisplayOption.description.getter` | owned value property: the parent declares 1 initializer(s) the receiver path refused, and only an init-less struct's getters are read on an owned value |
| `Foundation.URL.FormatStyle.HostDisplayOption.displayWhen:=Foundation.URL.FormatStyle.Component#false:matches=Swift.Set<Swift.String>#false->Foundation.URL.FormatStyle.HostDisplayOption` | parameter 0 has type "Foundation.URL.FormatStyle.Component": type "Foundation.URL.FormatStyle.Component" has no measured Go lowering |
| `Foundation.URL.FormatStyle.HostDisplayOption.encode:to=any Swift.Encoder#false` | receiver method is ambiguous or unsupported |
| `Foundation.URL.FormatStyle.HostDisplayOption.hash:into=Swift.Hasher#true` | receiver method with an inout parameter; the receiver wrapper takes values, not caller storage |
| `Foundation.URL.FormatStyle.HostDisplayOption.hashValue.getter` | owned value property: the parent declares 1 initializer(s) the receiver path refused, and only an init-less struct's getters are read on an owned value |
| `Foundation.URL.FormatStyle.HostDisplayOption.init(from: any Swift.Decoder)` | initializer is ambiguous or unsupported |
| `Foundation.URL.FormatStyle.HostDisplayOption.omitSpecificSubdomains:=Swift.Set<Swift.String>#false:includeMultiLevelSubdomains=Swift.Bool#false:when=Foundation.URL.FormatStyle.Component#false:matches=Swift.Set<Swift.String>#false->Foundation.URL.FormatStyle.HostDisplayOption` | parameter 2 has type "Foundation.URL.FormatStyle.Component": type "Foundation.URL.FormatStyle.Component" has no measured Go lowering |
| `Foundation.URL.FormatStyle.HostDisplayOption.omitWhen:=Foundation.URL.FormatStyle.Component#false:matches=Swift.Set<Swift.String>#false->Foundation.URL.FormatStyle.HostDisplayOption` | parameter 0 has type "Foundation.URL.FormatStyle.Component": type "Foundation.URL.FormatStyle.Component" has no measured Go lowering |
| `Foundation.URL.FormatStyle.encode:to=any Swift.Encoder#false` | receiver method is ambiguous or unsupported |
| `Foundation.URL.FormatStyle.hash:into=Swift.Hasher#true` | receiver method with an inout parameter; the receiver wrapper takes values, not caller storage |
| `Foundation.URL.FormatStyle.hashValue.getter` | property accessor is unresolved or unsupported |
| `Foundation.URL.FormatStyle.init(from: any Swift.Decoder)` | initializer is ambiguous or unsupported |
| `Foundation.URL.FormatStyle.init(scheme: Foundation.URL.FormatStyle.ComponentDisplayOption, user: Foundation.URL.FormatStyle.ComponentDisplayOption, password: Foundation.URL.FormatStyle.ComponentDisplayOption, host: Foundation.URL.FormatStyle.HostDisplayOption, port: Foundation.URL.FormatStyle.ComponentDisplayOption, path: Foundation.URL.FormatStyle.ComponentDisplayOption, query: Foundation.URL.FormatStyle.ComponentDisplayOption, fragment: Foundation.URL.FormatStyle.ComponentDisplayOption)` | initializer is ambiguous or unsupported |
| `Foundation.URL.ParseStrategy` | not a function; only functions are bound |
| `Foundation.URL.ParseStrategy.==:a=Foundation.URL.ParseStrategy#false:b=Foundation.URL.ParseStrategy#false->Swift.Bool` | name is not spellable as a Go identifier |
| `Foundation.URL.ParseStrategy.encode:to=any Swift.Encoder#false` | receiver method is ambiguous or unsupported |
| `Foundation.URL.ParseStrategy.hash:into=Swift.Hasher#true` | receiver method with an inout parameter; the receiver wrapper takes values, not caller storage |
| `Foundation.URL.ParseStrategy.hashValue.getter` | property accessor is unresolved or unsupported |
| `Foundation.URL.ParseStrategy.init(from: any Swift.Decoder)` | initializer is ambiguous or unsupported |
| `Foundation.URL.ParseStrategy.init(scheme: Foundation.URL.ParseStrategy.ComponentParseStrategy<Swift.String>, user: Foundation.URL.ParseStrategy.ComponentParseStrategy<Swift.String>, password: Foundation.URL.ParseStrategy.ComponentParseStrategy<Swift.String>, host: Foundation.URL.ParseStrategy.ComponentParseStrategy<Swift.String>, port: Foundation.URL.ParseStrategy.ComponentParseStrategy<Swift.Int>, path: Foundation.URL.ParseStrategy.ComponentParseStrategy<Swift.String>, query: Foundation.URL.ParseStrategy.ComponentParseStrategy<Swift.String>, fragment: Foundation.URL.ParseStrategy.ComponentParseStrategy<Swift.String>)` | unmeasured: String parameter |
| `Foundation.URL.Template` | not a function; only functions are bound |
| `Foundation.URL.Template.==:a=Foundation.URL.Template#false:b=Foundation.URL.Template#false->Swift.Bool` | name is not spellable as a Go identifier |
| `Foundation.URL.Template.Value` | not a function; only functions are bound |
| `Foundation.URL.Template.Value.==:a=Foundation.URL.Template.Value#false:b=Foundation.URL.Template.Value#false->Swift.Bool` | name is not spellable as a Go identifier |
| `Foundation.URL.Template.Value.hash:into=Swift.Hasher#true` | receiver method with an inout parameter; the receiver wrapper takes values, not caller storage |
| `Foundation.URL.Template.Value.hashValue.getter` | property accessor is unresolved or unsupported |
| `Foundation.URL.Template.VariableName` | not a function; only functions are bound |
| `Foundation.URL.Template.VariableName.==:a=Foundation.URL.Template.VariableName#false:b=Foundation.URL.Template.VariableName#false->Swift.Bool` | name is not spellable as a Go identifier |
| `Foundation.URL.Template.VariableName.hash:into=Swift.Hasher#true` | receiver method with an inout parameter; the receiver wrapper takes values, not caller storage |
| `Foundation.URL.Template.hash:into=Swift.Hasher#true` | receiver method with an inout parameter; the receiver wrapper takes values, not caller storage |
| `Foundation.URL.Template.hashValue.getter` | property accessor is unresolved or unsupported |
| `Foundation.URL.bookmarkData:options=Foundation.URL.BookmarkCreationOptions#false:includingResourceValuesForKeys=Swift.Set<Foundation.URLResourceKey>?#false:relativeTo=Foundation.URL?#false->Foundation.Data` | receiver method is ambiguous or unsupported |
| `Foundation.URL.init(fileURLWithFileSystemRepresentation: Swift.UnsafePointer<Swift.Int8>, isDirectory: Swift.Bool, relativeTo: Foundation.URL?)` | initializer is ambiguous or unsupported |
| `Foundation.URL.init(resolvingAliasFileAt: Foundation.URL, options: Foundation.URL.BookmarkResolutionOptions)` | initializer is ambiguous or unsupported |
| `Foundation.URL.init(resolvingBookmarkData: Foundation.Data, options: Foundation.URL.BookmarkResolutionOptions, relativeTo: Foundation.URL?, bookmarkDataIsStale: Swift.Bool)` | unsupported-shape: inout parameter of type Swift.Bool; only a whole-word integer pointee's storage is measured |
| `Foundation.URL.init?(dataRepresentation: Foundation.Data, relativeTo: Foundation.URL?, isAbsolute: Swift.Bool)` | failable-initializer: failable initializer; return representation is unmeasured |
| `Foundation.URL.init?(resolvingBookmarkData: Foundation.Data, options: Foundation.URL.BookmarkResolutionOptions, relativeTo: Foundation.URL?, bookmarkDataIsStale: Swift.Bool)` | failable-initializer: failable initializer; return representation is unmeasured |
| `Foundation.URL.promisedItemResourceValues:forKeys=Swift.Set<Foundation.URLResourceKey>#false->Foundation.URLResourceValues` | receiver method is ambiguous or unsupported |
| `Foundation.URL.removeCachedResourceValue:forKey=Foundation.URLResourceKey#false` | mutating-self: mutating method; self is inout and its storage is unmeasured |
| `Foundation.URL.resourceValues:forKeys=Swift.Set<Foundation.URLResourceKey>#false:fromBookmarkData=Foundation.Data#false->Foundation.URLResourceValues?` | parameter 0 has type "Swift.Set<Foundation.URLResourceKey>": set element Foundation.URLResourceKey: type "Foundation.URLResourceKey" is not one swifthashed can build |
| `Foundation.URL.setTemporaryResourceValue:=any Swift.Sendable#false:forKey=Foundation.URLResourceKey#false` | mutating-self: mutating method; self is inout and its storage is unmeasured |
| `Foundation.URL.withUnsafeFileSystemRepresentation:=(Swift.UnsafePointer<Swift.Int8>?) throws -> ResultType#false->ResultType` | generic: generic signature |
| `Foundation.URLComponents.init?(url: Foundation.URL, resolvingAgainstBaseURL: Swift.Bool)` | failable-initializer: failable initializer; return representation is unmeasured |
| `Foundation.URLComponents.rangeOfFragment.getter` | unsupported property type |
| `Foundation.URLComponents.rangeOfHost.getter` | unsupported property type |
| `Foundation.URLComponents.rangeOfPassword.getter` | unsupported property type |
| `Foundation.URLComponents.rangeOfPath.getter` | unsupported property type |
| `Foundation.URLComponents.rangeOfPort.getter` | unsupported property type |
| `Foundation.URLComponents.rangeOfQuery.getter` | unsupported property type |
| `Foundation.URLComponents.rangeOfScheme.getter` | unsupported property type |
| `Foundation.URLComponents.rangeOfUser.getter` | unsupported property type |
| `Foundation.URLError.BackgroundTaskCancelledReason` | not a function; only functions are bound |
| `Foundation.URLError.BackgroundTaskCancelledReason.init?(rawValue: Swift.Int)` | receiver parent is not a resilient struct |
| `Foundation.URLError.BackgroundTaskCancelledReason.rawValue.getter` | property accessor is unresolved or unsupported |
| `Foundation.URLError.Code` | not a function; only functions are bound |
| `Foundation.URLError.NetworkUnavailableReason` | not a function; only functions are bound |
| `Foundation.URLError.NetworkUnavailableReason.init?(rawValue: Swift.Int)` | receiver parent is not a resilient struct |
| `Foundation.URLError.NetworkUnavailableReason.rawValue.getter` | property accessor is unresolved or unsupported |
| `Foundation.URLError._nsError.getter` | unsupported property type |
| `Foundation.URLError.hashValue.getter` | property accessor is unresolved or unsupported |
| `Foundation.URLError.init(_nsError: Foundation.NSError)` | initializer is ambiguous or unsupported |
| `Foundation.URLRequest.==:lhs=Foundation.URLRequest#false:rhs=Foundation.URLRequest#false->Swift.Bool` | name is not spellable as a Go identifier |
| `Foundation.URLRequest.addValue:=Swift.String#false:forHTTPHeaderField=Swift.String#false` | mutating-self: mutating method; self is inout and its storage is unmeasured |
| `Foundation.URLRequest.allHTTPHeaderFields.getter,setter` | unsupported property type |
| `Foundation.URLRequest.allowsCellularAccess.getter,setter` | property accessor is unresolved or unsupported |
| `Foundation.URLRequest.allowsConstrainedNetworkAccess.getter,setter` | property accessor is unresolved or unsupported |
| `Foundation.URLRequest.allowsExpensiveNetworkAccess.getter,setter` | property accessor is unresolved or unsupported |
| `Foundation.URLRequest.allowsPersistentDNS.getter,setter` | property accessor is unresolved or unsupported |
| `Foundation.URLRequest.allowsUltraConstrainedNetworkAccess.getter,setter` | unavailable: introduced in macOS 26.1; the target is macOS 26.0 |
| `Foundation.URLRequest.assumesHTTP3Capable.getter,setter` | property accessor is unresolved or unsupported |
| `Foundation.URLRequest.attribution.getter,setter` | unsupported property type |
| `Foundation.URLRequest.cachePolicy.getter,setter` | unsupported property type |
| `Foundation.URLRequest.cookiePartitionIdentifier.getter,setter` | property accessor is unresolved or unsupported |
| `Foundation.URLRequest.hash:into=Swift.Hasher#true` | receiver method with an inout parameter; the receiver wrapper takes values, not caller storage |
| `Foundation.URLRequest.hashValue.getter` | property accessor is unresolved or unsupported |
| `Foundation.URLRequest.httpBody.getter,setter` | unsupported property type |
| `Foundation.URLRequest.httpBodyStream.getter,setter` | unsupported property type |
| `Foundation.URLRequest.httpMethod.getter,setter` | property accessor is unresolved or unsupported |
| `Foundation.URLRequest.httpShouldHandleCookies.getter,setter` | property accessor is unresolved or unsupported |
| `Foundation.URLRequest.httpShouldUsePipelining.getter,setter` | property accessor is unresolved or unsupported |
| `Foundation.URLRequest.init(url: Foundation.URL, cachePolicy: Foundation.URLRequest.CachePolicy, timeoutInterval: Foundation.TimeInterval)` | initializer is ambiguous or unsupported |
| `Foundation.URLRequest.mainDocumentURL.getter,setter` | unsupported property type |
| `Foundation.URLRequest.networkServiceType.getter,setter` | unsupported property type |
| `Foundation.URLRequest.requiresDNSSECValidation.getter,setter` | property accessor is unresolved or unsupported |
| `Foundation.URLRequest.setValue:=Swift.String?#false:forHTTPHeaderField=Swift.String#false` | mutating-self: mutating method; self is inout and its storage is unmeasured |
| `Foundation.URLRequest.timeoutInterval.getter,setter` | property accessor is unresolved or unsupported |
| `Foundation.URLRequest.url.getter,setter` | unsupported property type |
| `Foundation.URLRequest.value:forHTTPHeaderField=Swift.String#false->Swift.String?` | unmeasured: String parameter result |
| `Foundation.URLResource.==:a=Foundation.URLResource#false:b=Foundation.URLResource#false->Swift.Bool` | name is not spellable as a Go identifier |
| `Foundation.URLResource.bundle.getter` | unsupported property type |
| `Foundation.URLResource.encode:to=any Swift.Encoder#false` | receiver method is ambiguous or unsupported |
| `Foundation.URLResource.hash:into=Swift.Hasher#true` | receiver method with an inout parameter; the receiver wrapper takes values, not caller storage |
| `Foundation.URLResource.hashValue.getter` | property accessor is unresolved or unsupported |
| `Foundation.URLResource.init(from: any Swift.Decoder)` | initializer is ambiguous or unsupported |
| `Foundation.URLResource.init(name: Swift.String, subdirectory: Swift.String?, locale: Foundation.Locale, bundle: Foundation.Bundle)` | unmeasured: String parameter |
| `Foundation.URLResource.locale.getter` | unsupported property type |
| `Foundation.URLResource.name.getter` | property accessor is unresolved or unsupported |
| `Foundation.URLResource.subdirectory.getter` | property accessor is unresolved or unsupported |
| `Foundation.URLResourceValues.allValues.getter` | unsupported property type |
| `Foundation.URLResourceValues.fileResourceIdentifier.getter` | unsupported property type |
| `Foundation.URLResourceValues.fileSecurity.getter,setter` | unsupported property type |
| `Foundation.URLResourceValues.generationIdentifier.getter` | unsupported property type |
| `Foundation.URLResourceValues.quarantineProperties.getter,setter` | unsupported property type |
| `Foundation.URLResourceValues.ubiquitousItemDownloadingError.getter` | unsupported property type |
| `Foundation.URLResourceValues.ubiquitousItemUploadingError.getter` | unsupported property type |
| `Foundation.URLResourceValues.volumeIdentifier.getter` | unsupported property type |
| `Foundation.ext:URL.FormatStyle.format:=Foundation.URL#false->Swift.String` | unsupported-shape: member of extension Foundation.URL.FormatStyle; extension has conformance |
| `Foundation.ext:URL.FormatStyle.parseStrategy.getter` | unsupported-shape: member of extension Foundation.URL.FormatStyle; extension has conformance |
| `Foundation.ext:URL.ParseStrategy.consuming:=Swift.String#false:startingAt=Swift.String.Index#false:in=Swift.Range<Swift.String.Index>#false->(upperBound: Swift.String.Index, output: Foundation.URL)?` | unsupported-shape: member of extension Foundation.URL.ParseStrategy; extension has conformance |
| `Foundation.ext:URL.ParseStrategy.parse:=Swift.String#false->Foundation.URL` | unsupported-shape: member of extension Foundation.URL.ParseStrategy; extension has conformance |
| `Foundation.ext:URL.Template.Value.init(arrayLiteral: Swift.String...)` | unsupported-shape: member of extension Foundation.URL.Template.Value; extension has conformance |
| `Foundation.ext:URL.Template.Value.init(dictionaryLiteral: (Swift.String, Swift.String)...)` | unsupported-shape: member of extension Foundation.URL.Template.Value; extension has conformance |
| `Foundation.ext:URL.Template.Value.init(stringLiteral: Swift.String)` | unsupported-shape: member of extension Foundation.URL.Template.Value; extension has conformance |
| `Foundation.ext:URL._bridgeToObjectiveC->Foundation.NSURL` | unsupported-shape: member of extension Foundation.URL; extension has conformance |
| `Foundation.ext:URL._conditionallyBridgeFromObjectiveC:=Foundation.NSURL#false:result=Foundation.URL?#true->Swift.Bool` | unsupported-shape: member of extension Foundation.URL; extension has conformance |
| `Foundation.ext:URL._forceBridgeFromObjectiveC:=Foundation.NSURL#false:result=Foundation.URL?#true` | unsupported-shape: member of extension Foundation.URL; extension has conformance |
| `Foundation.ext:URL._unconditionallyBridgeFromObjectiveC:=Foundation.NSURL?#false->Foundation.URL` | unsupported-shape: member of extension Foundation.URL; extension has conformance |
| `Foundation.ext:URL.append:component=S#false:directoryHint=Foundation.URL.DirectoryHint#false` | generic-runtime: conformance requirement S : Swift.StringProtocol; no witness table is acquired |
| `Foundation.ext:URL.append:components=S...#false:directoryHint=Foundation.URL.DirectoryHint#false` | generic-runtime: conformance requirement S : Swift.StringProtocol; no witness table is acquired |
| `Foundation.ext:URL.append:path=S#false:directoryHint=Foundation.URL.DirectoryHint#false` | generic-runtime: conformance requirement S : Swift.StringProtocol; no witness table is acquired |
| `Foundation.ext:URL.appending:component=S#false:directoryHint=Foundation.URL.DirectoryHint#false->Foundation.URL` | generic-runtime: conformance requirement S : Swift.StringProtocol; no witness table is acquired |
| `Foundation.ext:URL.appending:components=S...#false:directoryHint=Foundation.URL.DirectoryHint#false->Foundation.URL` | generic-runtime: conformance requirement S : Swift.StringProtocol; no witness table is acquired |
| `Foundation.ext:URL.appending:path=S#false:directoryHint=Foundation.URL.DirectoryHint#false->Foundation.URL` | generic-runtime: conformance requirement S : Swift.StringProtocol; no witness table is acquired |
| `Foundation.ext:URL.customPlaygroundQuickLook.getter` | unsupported-shape: member of extension Foundation.URL; extension has conformance |
| `Foundation.ext:URL.encode:to=any Swift.Encoder#false` | unsupported-shape: member of extension Foundation.URL; extension has conformance |
| `Foundation.ext:URL.formatted:=F#false->F.FormatOutput` | generic-runtime: conformance requirement F : Foundation.FormatStyle; no witness table is acquired |
| `Foundation.ext:URL.init(_: T.ParseInput, strategy: T)` | generic-runtime: conformance requirement T : Foundation.ParseStrategy; no witness table is acquired |
| `Foundation.ext:URL.init(filePath: Swift.String, directoryHint: Foundation.URL.DirectoryHint, relativeTo: Foundation.URL?)` | initializer of extension URL; the initializer mangler carries one module and an extension member needs the extended type's as well |
| `Foundation.ext:URL.init(fileReferenceLiteralResourceName: Swift.String)` | unsupported-shape: member of extension Foundation.URL; extension has conformance |
| `Foundation.ext:URL.init(for: Foundation.FileManager.SearchPathDirectory, in: Foundation.FileManager.SearchPathDomainMask, appropriateFor: Foundation.URL?, create: Swift.Bool)` | initializer of extension URL; the initializer mangler carries one module and an extension member needs the extended type's as well |
| `Foundation.ext:URL.init(from: any Swift.Decoder)` | unsupported-shape: member of extension Foundation.URL; extension has conformance |
| `Foundation.ext:URL.init?(_: System.FilePath)` | failable-initializer: failable initializer; return representation is unmeasured |
| `Foundation.ext:URL.init?(_: System.FilePath, isDirectory: Swift.Bool)` | failable-initializer: failable initializer; return representation is unmeasured |
| `Foundation.ext:URL.init?(filePath: System.FilePath, directoryHint: Foundation.URL.DirectoryHint)` | emit-into-client: body is emitted into the client; no ABI symbol exists to call |
| `Foundation.ext:URL.init?(resource: Foundation.URLResource)` | failable-initializer: failable initializer; return representation is unmeasured |
| `Foundation.ext:URL.init?(template: Foundation.URL.Template, variables: [Foundation.URL.Template.VariableName : Foundation.URL.Template.Value])` | failable-initializer: failable initializer; return representation is unmeasured |
| `Foundation.ext:URL.lines.getter` | generic: generic signature |
| `Foundation.ext:URL.resourceBytes.getter` | unmeasured: property; no accessor symbol is mangled or called |
| `Foundation.ext:URLComponents._bridgeToObjectiveC->Foundation.NSURLComponents` | unsupported-shape: member of extension Foundation.URLComponents; extension has conformance |
| `Foundation.ext:URLComponents._conditionallyBridgeFromObjectiveC:=Foundation.NSURLComponents#false:result=Foundation.URLComponents?#true->Swift.Bool` | unsupported-shape: member of extension Foundation.URLComponents; extension has conformance |
| `Foundation.ext:URLComponents._forceBridgeFromObjectiveC:=Foundation.NSURLComponents#false:result=Foundation.URLComponents?#true` | unsupported-shape: member of extension Foundation.URLComponents; extension has conformance |
| `Foundation.ext:URLComponents._getObjectiveCType->any Any.Type` | unsupported-shape: member of extension Foundation.URLComponents; extension has conformance |
| `Foundation.ext:URLComponents._unconditionallyBridgeFromObjectiveC:=Foundation.NSURLComponents?#false->Foundation.URLComponents` | unsupported-shape: member of extension Foundation.URLComponents; extension has conformance |
| `Foundation.ext:URLComponents.customMirror.getter` | unsupported-shape: member of extension Foundation.URLComponents; extension has conformance |
| `Foundation.ext:URLComponents.encode:to=any Swift.Encoder#false` | unsupported-shape: member of extension Foundation.URLComponents; extension has conformance |
| `Foundation.ext:URLComponents.init(from: any Swift.Decoder)` | unsupported-shape: member of extension Foundation.URLComponents; extension has conformance |
| `Foundation.ext:URLRequest._bridgeToObjectiveC->Foundation.NSURLRequest` | unsupported-shape: member of extension Foundation.URLRequest; extension has conformance |
| `Foundation.ext:URLRequest._conditionallyBridgeFromObjectiveC:=Foundation.NSURLRequest#false:result=Foundation.URLRequest?#true->Swift.Bool` | unsupported-shape: member of extension Foundation.URLRequest; extension has conformance |
| `Foundation.ext:URLRequest._forceBridgeFromObjectiveC:=Foundation.NSURLRequest#false:result=Foundation.URLRequest?#true` | unsupported-shape: member of extension Foundation.URLRequest; extension has conformance |
| `Foundation.ext:URLRequest._getObjectiveCType->any Any.Type` | unsupported-shape: member of extension Foundation.URLRequest; extension has conformance |
| `Foundation.ext:URLRequest._unconditionallyBridgeFromObjectiveC:=Foundation.NSURLRequest?#false->Foundation.URLRequest` | unsupported-shape: member of extension Foundation.URLRequest; extension has conformance |
| `Foundation.ext:URLRequest.customMirror.getter` | unsupported-shape: member of extension Foundation.URLRequest; extension has conformance |
| `Foundation.ext:URLResourceValues.ubiquitousItemIsSyncPaused.getter` | unmeasured: property; no accessor symbol is mangled or called |
| `Foundation.ext:URLResourceValues.ubiquitousItemSupportedSyncControls.getter` | unmeasured: property; no accessor symbol is mangled or called |
