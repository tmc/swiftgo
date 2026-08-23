import SwiftUI

@inline(never)
public func leadingStack() -> some View {
    VStack(alignment: .leading) { EmptyView() }
}

@inline(never)
public func topStack() -> some View {
    HStack(alignment: .top) { EmptyView() }
}
