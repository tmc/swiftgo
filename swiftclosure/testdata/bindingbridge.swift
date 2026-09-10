import SwiftUI

private var bindingA: BindingBox?
private var bindingB: BindingBox?
private var liveBindingBoxes = 0

public final class BindingBox {
    private let binding: Binding<String>

    fileprivate init(get: @escaping () -> String, set: @escaping (String) -> Void) {
        binding = Binding(get: get, set: set)
        liveBindingBoxes += 1
    }

    deinit {
        liveBindingBoxes -= 1
    }

    fileprivate var value: String {
        get { binding.wrappedValue }
        set { binding.wrappedValue = newValue }
    }
}

public func installA(_ get: @escaping () -> String, _ set: @escaping (String) -> Void) {
    bindingA = BindingBox(get: get, set: set)
}

public func installB(_ get: @escaping () -> String, _ set: @escaping (String) -> Void) {
    bindingB = BindingBox(get: get, set: set)
}

public func installNull() {
    bindingA = BindingBox(get: { "" }, set: { _ in })
    bindingB = BindingBox(get: { "" }, set: { _ in })
}

public func readA() -> String {
    bindingA?.value ?? ""
}

public func readB() -> String {
    bindingB?.value ?? ""
}

public func writeA(_ value: String) {
    bindingA?.value = value
}

public func writeB(_ value: String) {
    bindingB?.value = value
}

public func clearA() {
    bindingA = nil
}

public func clearB() {
    bindingB = nil
}

public func bindingBoxLiveCount() -> Int {
    liveBindingBoxes
}
