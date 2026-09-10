import AppKit
import SwiftUI

private var bindingA: BindingBox?
private var bindingB: BindingBox?
private var liveBindingBoxes = 0
private var textFieldWindow: NSWindow?
private var textFieldWindowDelegate: TextFieldWindowDelegate?
private var textFieldModel: TextFieldModel?
private var retiredTextFieldModel: TextFieldModel?
private var lastTextFieldUpdateCount = 0
private var staleTextFieldActionCount = 0
private var callbackRetirementEnabled = true
private var heldTextFieldActionCount = 0
private var heldTextFieldActions: [() -> Void] = []

// CallbackHolder is the cross-language ownership boundary. SwiftUI may retain
// a Binding closure after window close, but retiring the holder releases the
// Go callbacks while leaving that cached closure safe to call.
private final class CallbackHolder {
    var get: (() -> String)?
    var set: ((String) -> Void)?

    init(get: @escaping () -> String, set: @escaping (String) -> Void) {
        self.get = get
        self.set = set
    }

    func retire() {
        guard callbackRetirementEnabled else { return }
        get = nil
        set = nil
    }
}

public final class BindingBox {
    fileprivate let binding: Binding<String>
    fileprivate let callbacks: CallbackHolder

    fileprivate init(get: @escaping () -> String, set: @escaping (String) -> Void) {
        let callbacks = CallbackHolder(get: get, set: set)
        self.callbacks = callbacks
        binding = Binding(
            get: { callbacks.get?() ?? "" },
            set: { callbacks.set?($0) })
        liveBindingBoxes += 1
    }

    deinit {
        liveBindingBoxes -= 1
    }

    fileprivate var value: String {
        get { binding.wrappedValue }
        set { binding.wrappedValue = newValue }
    }

    fileprivate func retire() {
        callbacks.retire()
    }
}

private final class TextFieldWindowDelegate: NSObject, NSWindowDelegate {
    func windowWillClose(_ notification: Notification) {
        NSApp.stop(nil)
    }
}

private final class TextFieldModel: ObservableObject {
    let binding: Binding<String>
    private let callbacks: CallbackHolder
    @Published var revision = 0
    private(set) var updates = 0

    init(binding: Binding<String>, callbacks: CallbackHolder) {
        self.binding = binding
        self.callbacks = callbacks
    }

    func apply(_ value: String) {
        binding.wrappedValue = value
        updates += 1
        revision += 1
    }

    func retireCallbacks() {
        callbacks.retire()
    }
}

private struct BridgeTextField: View {
    @ObservedObject var model: TextFieldModel

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("SwiftGo Binding<String> bridge")
            TextField("Type here", text: model.binding)
                .textFieldStyle(.roundedBorder)
        }
        .padding(24)
    }
}

public func installA(_ get: @escaping () -> String, _ set: @escaping (String) -> Void) {
    bindingA?.retire()
    bindingA = BindingBox(get: get, set: set)
}

public func installB(_ get: @escaping () -> String, _ set: @escaping (String) -> Void) {
    bindingB?.retire()
    bindingB = BindingBox(get: get, set: set)
}

public func installNull() {
    bindingA?.retire()
    bindingB?.retire()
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
    bindingA?.retire()
    bindingA = nil
}

public func clearB() {
    bindingB?.retire()
    bindingB = nil
}

public func bindingBoxLiveCount() -> Int {
    liveBindingBoxes
}

public func isMainThread() -> Bool {
    Thread.isMainThread
}

// showTextField creates the native window and returns. scheduleA updates the
// same Binding on the main queue while the window is open.
public func showTextField() {
    guard let bindingA else { return }
    let app = NSApplication.shared
    app.setActivationPolicy(.regular)

    let model = TextFieldModel(binding: bindingA.binding, callbacks: bindingA.callbacks)
    let view = NSHostingView(rootView: BridgeTextField(model: model))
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
    textFieldModel = model
    lastTextFieldUpdateCount = 0
    window.makeKeyAndOrderFront(nil)
    app.activate(ignoringOtherApps: true)
}

// runTextField runs until the close button or closeTextField stops the loop.
// The model remains reachable after close so tests can prove that explicit
// retirement, rather than SwiftUI graph destruction, releases Go callbacks.
public func runTextField() {
    guard textFieldWindow != nil else { return }
    NSApplication.shared.run()
    textFieldWindow?.contentView = nil
    textFieldWindow?.delegate = nil
    textFieldWindow?.orderOut(nil)
    textFieldWindow = nil
    textFieldWindowDelegate = nil
    lastTextFieldUpdateCount = textFieldModel?.updates ?? 0
    retiredTextFieldModel = textFieldModel
    textFieldModel = nil
}

public func closeTextField() {
    textFieldWindow?.close()
}

public func textFieldVisible() -> Bool {
    textFieldWindow?.isVisible ?? false
}

public func textFieldUpdateCount() -> Int {
    textFieldModel?.updates ?? lastTextFieldUpdateCount
}

public func scheduleA(_ value: String, afterMilliseconds: Int) {
    weak let model = textFieldModel
    let action = {
        guard let model, textFieldModel === model else {
            staleTextFieldActionCount += 1
            return
        }
        model.apply(value)
    }
    scheduleTextFieldAction(action, afterMilliseconds: afterMilliseconds)
}

public func scheduleCloseTextField(afterMilliseconds: Int) {
    weak let window = textFieldWindow
    let action = {
        guard let window, textFieldWindow === window else {
            staleTextFieldActionCount += 1
            return
        }
        window.close()
    }
    scheduleTextFieldAction(action, afterMilliseconds: afterMilliseconds)
}

private func scheduleTextFieldAction(_ action: @escaping () -> Void, afterMilliseconds: Int) {
    if heldTextFieldActionCount > 0 {
        heldTextFieldActionCount -= 1
        heldTextFieldActions.append(action)
        return
    }
    DispatchQueue.main.asyncAfter(deadline: .now() + .milliseconds(afterMilliseconds), execute: action)
}

public func textFieldStaleActionCount() -> Int {
    staleTextFieldActionCount
}

// holdNextTextFieldActions and releaseHeldTextFieldActions are generated
// controls for firing delayed actions after a window has been reopened.
public func holdNextTextFieldActions(_ count: Int) {
    heldTextFieldActionCount = count
}

public func releaseHeldTextFieldActions() {
    let actions = heldTextFieldActions
    heldTextFieldActions.removeAll()
    actions.forEach { $0() }
}

// setCallbackRetirementEnabled is a generated-control hook. Production keeps
// retirement enabled; tests disable only this holder release to prove that the
// retained SwiftUI Binding otherwise keeps Go callback owners live.
public func setCallbackRetirementEnabled(_ enabled: Bool) {
    callbackRetirementEnabled = enabled
}

// repairRetiredTextFieldCallbacks is a generated-control hook that reaches
// the holder retained by the closed window's cached Binding.
public func repairRetiredTextFieldCallbacks() {
    retiredTextFieldModel?.retireCallbacks()
}

public func readRetiredTextField() -> String {
    retiredTextFieldModel?.binding.wrappedValue ?? ""
}

public func writeRetiredTextField(_ value: String) {
    retiredTextFieldModel?.binding.wrappedValue = value
}

public func dropRetiredTextField() {
    retiredTextFieldModel = nil
}
