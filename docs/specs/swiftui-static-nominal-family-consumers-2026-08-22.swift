import SwiftUI

@MainActor @inline(never)
public func consumeAnimation(_ view: AnyView) -> some View {
    view.animation(.easeIn)
}

@MainActor @inline(never)
public func consumeGlassEffectTransition(_ view: AnyView) -> some View {
    view.glassEffectTransition(.identity)
}

@MainActor @inline(never)
public func consumeGlassVariant(_ view: AnyView) -> some View {
    view.glassEffect(.regular)
}

@MainActor @inline(never)
public func consumeHorizontalAlignment() -> some View {
    VStack(alignment: .leading) { EmptyView() }
}

@MainActor @inline(never)
public func consumePointerStyle(_ view: AnyView) -> some View {
    view.pointerStyle(.link)
}

@MainActor @inline(never)
public func consumeScrollBounce(_ view: AnyView) -> some View {
    view.scrollBounceBehavior(.always, axes: .vertical)
}

@MainActor @inline(never)
public func consumeSubmitLabel(_ view: AnyView) -> some View {
    view.submitLabel(.done)
}

@MainActor @inline(never)
public func consumeSymbolRenderingMode(_ view: AnyView) -> some View {
    view.symbolRenderingMode(.monochrome)
}

@MainActor @inline(never)
public func consumeToolbarItemPlacement(_ view: AnyView) -> some View {
    view.toolbar {
        ToolbarItem(placement: .primaryAction) { EmptyView() }
    }
}

@MainActor @inline(never)
public func consumeToolbarRole(_ view: AnyView) -> some View {
    view.toolbarRole(.editor)
}

@MainActor @inline(never)
public func consumeTransition(_ view: AnyView) -> some View {
    view.transition(.opacity)
}

@MainActor @inline(never)
public func consumeVerticalAlignment() -> some View {
    HStack(alignment: .center) { EmptyView() }
}

@MainActor @inline(never)
public func consumeWeight(_ view: AnyView) -> some View {
    view.fontWeight(.bold)
}
