// Package swiftui builds offscreen SwiftUI view trees on macOS.
//
// It currently provides only constructors whose direct Swift ABI and bridge
// differential have been measured. Run confines all SwiftUI work to the
// process main thread and is not recursive. Views belong to their App and Run
// callback and must not escape or cross App ownership boundaries.
//
// # Testing: the render oracle
//
// The differential tests in this package are not self-contained. Each one
// renders a view twice, once through swiftgo and once through the
// SwiftUIBridge product built from the internal/swift package of
// github.com/tmc/swiftui, and compares the two PNGs. That repository is a
// separate checkout; nothing in this module contains it.
//
// The checkout is located as $SWIFTUI_SIBLING_REPO when set, and otherwise as
// the swiftui directory beside this module's directory. Either way the oracle
// source is <checkout>/internal/swift, which must contain Package.swift:
//
//	git clone https://github.com/tmc/swiftui
//	SWIFTUI_SIBLING_REPO=$PWD/swiftui \
//		go test -count=1 -timeout 90m -tags swiftuioracle ./swiftui/
//
// Without the checkout the oracle tests SKIP, naming the path they looked
// for; they never pass vacuously. A run that skipped them prints a tally to
// stderr. Set SWIFTUI_ORACLE_REQUIRED=1 to turn a missing checkout into a
// failure, which is what a CI job that is meant to have it should do.
//
// The skip is for an absent checkout only. A checkout that is present but
// whose bridge fails to build, or whose rendering disagrees with swiftgo, is
// a failure and stays one.
package swiftui
