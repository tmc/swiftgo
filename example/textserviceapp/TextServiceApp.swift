import AppKit
import SwiftUI

private var inputBox: BindingBox?
private var modeBox: BindingBox?
private var resultBox: BindingBox?
private var requestBox: BindingBox?
private var closeBox: BindingBox?
private var serviceWindow: NSWindow?
private var serviceWindowDelegate: ServiceWindowDelegate?
private var serviceModel: ServiceModel?
private var retiredServiceModel: ServiceModel?
private var refreshCount = 0
private var callbackRetirementEnabled = true

// CallbackHolder keeps the SwiftUI closure graph separate from Go callback
// ownership. Retiring a holder leaves a cached Binding safe to invoke.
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
    }

    fileprivate func retire() { callbacks.retire() }
}

private final class ServiceWindowDelegate: NSObject, NSWindowDelegate {
    let onClose: () -> Void

    init(onClose: @escaping () -> Void) { self.onClose = onClose }

    func windowWillClose(_ notification: Notification) {
        onClose()
        NSApp.stop(nil)
    }
}

private final class ServiceModel: ObservableObject {
    let input: Binding<String>
    let mode: Binding<String>
    let result: Binding<String>
    let request: Binding<String>
    let close: Binding<String>
    let holders: [CallbackHolder]
    @Published var revision = 0

    init(input: Binding<String>, mode: Binding<String>, result: Binding<String>, request: Binding<String>, close: Binding<String>, holders: [CallbackHolder]) {
        self.input = input
        self.mode = mode
        self.result = result
        self.request = request
        self.close = close
        self.holders = holders
    }

    func process() {
        request.wrappedValue = mode.wrappedValue + "\u{1f}" + input.wrappedValue
    }

    func processAlternate() {
        request.wrappedValue = "utf8\u{1f}wrong action"
    }

    func refresh() {
        refreshCount += 1
        revision += 1
    }

    func retireCallbacks() {
        holders.forEach { $0.retire() }
    }
}

private struct ServiceView: View {
    @ObservedObject var model: ServiceModel

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("SwiftGo text analysis")
                .font(.headline)
            TextField("Text to analyze", text: model.input)
                .textFieldStyle(.roundedBorder)
            Picker("Units", selection: model.mode) {
                Text("Unicode scalars").tag("scalars")
                Text("UTF-8 bytes").tag("utf8")
            }
            .pickerStyle(.segmented)
            Button("Process") { model.process() }
            Text(model.result.wrappedValue)
                .accessibilityIdentifier("text-service-result")
        }
        .padding(24)
        .frame(width: 440)
    }
}

private func replace(_ slot: inout BindingBox?, get: @escaping () -> String, set: @escaping (String) -> Void) {
    slot?.retire()
    slot = BindingBox(get: get, set: set)
}

public func installInput(_ get: @escaping () -> String, _ set: @escaping (String) -> Void) { replace(&inputBox, get: get, set: set) }
public func installMode(_ get: @escaping () -> String, _ set: @escaping (String) -> Void) { replace(&modeBox, get: get, set: set) }
public func installResult(_ get: @escaping () -> String, _ set: @escaping (String) -> Void) { replace(&resultBox, get: get, set: set) }
public func installRequest(_ get: @escaping () -> String, _ set: @escaping (String) -> Void) { replace(&requestBox, get: get, set: set) }
public func installClose(_ get: @escaping () -> String, _ set: @escaping (String) -> Void) { replace(&closeBox, get: get, set: set) }

public func installNull() {
    replace(&inputBox, get: { "" }, set: { _ in })
    replace(&modeBox, get: { "scalars" }, set: { _ in })
    replace(&resultBox, get: { "" }, set: { _ in })
    replace(&requestBox, get: { "" }, set: { _ in })
    replace(&closeBox, get: { "" }, set: { _ in })
}

public func clearInput() { inputBox?.retire(); inputBox = nil }
public func clearMode() { modeBox?.retire(); modeBox = nil }
public func clearResult() { resultBox?.retire(); resultBox = nil }
public func clearRequest() { requestBox?.retire(); requestBox = nil }
public func clearClose() { closeBox?.retire(); closeBox = nil }
public func writeInput(_ value: String) { inputBox?.binding.wrappedValue = value }
public func writeMode(_ value: String) { modeBox?.binding.wrappedValue = value }
public func isMainThread() -> Bool { Thread.isMainThread }
public func serviceAppVisible() -> Bool { serviceWindow?.isVisible ?? false }
public func serviceAppRefreshCount() -> Int { refreshCount }

public func showServiceApp() {
    guard let inputBox, let modeBox, let resultBox, let requestBox, let closeBox else { return }
    let app = NSApplication.shared
    app.setActivationPolicy(.regular)
    let model = ServiceModel(input: inputBox.binding, mode: modeBox.binding, result: resultBox.binding, request: requestBox.binding, close: closeBox.binding, holders: [inputBox.callbacks, modeBox.callbacks, resultBox.callbacks, requestBox.callbacks, closeBox.callbacks])
    let view = NSHostingView(rootView: ServiceView(model: model))
    let window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 460, height: 260), styleMask: [.titled, .closable], backing: .buffered, defer: false)
    let delegate = ServiceWindowDelegate { model.close.wrappedValue = "closed" }
    window.delegate = delegate
    window.contentView = view
    window.title = "SwiftGo text analysis"
    window.center()
    serviceWindow = window
    serviceWindowDelegate = delegate
    serviceModel = model
    refreshCount = 0
    window.makeKeyAndOrderFront(nil)
    app.activate(ignoringOtherApps: true)
}

public func runServiceApp() {
    guard serviceWindow != nil else { return }
    NSApplication.shared.run()
    serviceWindow?.contentView = nil
    serviceWindow?.delegate = nil
    serviceWindow?.orderOut(nil)
    serviceWindow = nil
    serviceWindowDelegate = nil
    retiredServiceModel = serviceModel
    serviceModel = nil
}

public func closeServiceApp() { serviceWindow?.close() }

// triggerServiceApp follows the Button action exactly and exists only for
// programmatic control of the same application workflow.
public func triggerServiceApp() { serviceModel?.process() }
public func triggerServiceAppAlternate() { serviceModel?.processAlternate() }

// scheduleServiceAppRefresh is safe from a service worker: it does not wait
// for the main thread and only refreshes the currently open model.
public func scheduleServiceAppRefresh() {
    DispatchQueue.main.async { serviceModel?.refresh() }
}

public func scheduleCloseServiceApp(afterMilliseconds: Int) {
    DispatchQueue.main.asyncAfter(deadline: .now() + .milliseconds(afterMilliseconds)) { serviceWindow?.close() }
}

public func setCallbackRetirementEnabled(_ enabled: Bool) { callbackRetirementEnabled = enabled }
public func repairRetiredServiceCallbacks() { retiredServiceModel?.retireCallbacks() }
public func dropRetiredServiceApp() { retiredServiceModel = nil }
