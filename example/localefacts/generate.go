package main

// Regenerate internal/foundation. The -failableinits list must match
// failableinits in internal/foundation/swiftgen.json; gen rewrites that file
// from these flags.
//
//go:generate sh -c "cd ../.. && go run ./cmd/swiftgo gen -macos 26.0 -arch arm64e -failableinits 'Foundation.URL.init?(string: Swift.String)' -failableinits 'Foundation.URL.init?(string: Swift.String, encodingInvalidCharacters: Swift.Bool)' -failableinits 'Foundation.URL.init?(string: Swift.String, relativeTo: Foundation.URL?)' -failableinits 'Foundation.URL.init?(dataRepresentation: Foundation.Data, relativeTo: Foundation.URL?, isAbsolute: Swift.Bool)' -failableinits 'Foundation.URLComponents.init?(string: Swift.String)' -failableinits 'Foundation.URLComponents.init?(string: Swift.String, encodingInvalidCharacters: Swift.Bool)' -verify-samples example/localefacts/internal/foundation/verify_samples.json /Applications/Xcode.app/Contents/Developer/Platforms/MacOSX.platform/Developer/SDKs/MacOSX.sdk/System/Library/Frameworks/Foundation.framework/Modules/Foundation.swiftmodule/arm64e-apple-macos.swiftinterface Foundation /System/Library/Frameworks/Foundation.framework/Foundation -o example/localefacts/internal/foundation"
