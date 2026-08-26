import SwiftUI

public func makeButton(_ action: @escaping () -> Void) -> Button<Text> {
	Button("tap", action: action)
}
