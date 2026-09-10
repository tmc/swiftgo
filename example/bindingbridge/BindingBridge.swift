import AppKit
import SwiftUI

private var bindingA: BindingBox?
private var bindingB: BindingBox?
private var liveBindingBoxes = 0
private var textFieldWindow: NSWindow?
private var textFieldWindowDelegate: TextFieldWindowDelegate?

public final class BindingBox {
    fileprivate let binding: Binding<String>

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

private final class TextFieldWindowDelegate: NSObject, NSWindowDelegate {
    func windowWillClose(_ notification: Notification) {
        NSApp.stop(nil)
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

// runTextField owns a small native window until its close button is pressed.
// Its Binding is installed by installA, so text entry calls the Go setter.
public func runTextField() {
    guard let bindingA else { return }
    let app = NSApplication.shared
    app.setActivationPolicy(.regular)

    let root = VStack(alignment: .leading, spacing: 12) {
        Text("SwiftGo Binding<String> bridge")
        TextField("Type here", text: bindingA.binding)
            .textFieldStyle(.roundedBorder)
    }
    .padding(24)
    let view = NSHostingView(rootView: root)
    let window = NSWindow(
        contentRect: NSRect(x: 0, y: 0, width: 420, height: 150),
        styleMask: [.titled, .closable],
        backing: .buffered,
        defer: false)
    let delegate = TextFieldWindowDelegate()
    window.delegate = delegate
    window.contentView = view
    window.title = "SwiftGo Binding bridge"
    window.center()
    textFieldWindow = window
    textFieldWindowDelegate = delegate
    window.makeKeyAndOrderFront(nil)
    app.activate(ignoringOtherApps: true)
    app.run()
    textFieldWindow = nil
    textFieldWindowDelegate = nil
}
