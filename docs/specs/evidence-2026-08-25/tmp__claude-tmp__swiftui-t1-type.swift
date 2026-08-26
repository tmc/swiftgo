import SwiftUI

public func twoChildren() -> VStack<TupleView<(AnyView, AnyView)>> {
	VStack {
		AnyView(Text("first"))
		AnyView(Text("second"))
	}
}

public func threeChildren() -> VStack<TupleView<(AnyView, AnyView, AnyView)>> {
	VStack {
		AnyView(Text("one"))
		AnyView(Text("two"))
		AnyView(Text("three"))
	}
}

public func tenChildren() -> VStack<TupleView<(AnyView, AnyView, AnyView, AnyView, AnyView, AnyView, AnyView, AnyView, AnyView, AnyView)>> {
	VStack {
		AnyView(Text("1")); AnyView(Text("2")); AnyView(Text("3")); AnyView(Text("4")); AnyView(Text("5"))
		AnyView(Text("6")); AnyView(Text("7")); AnyView(Text("8")); AnyView(Text("9")); AnyView(Text("10"))
	}
}
