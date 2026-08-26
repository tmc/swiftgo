import SwiftUI

@inline(never)
func make(_ values: [AnyView]) -> ForEach<[Int], Int, AnyView> {
    ForEach(Array(values.indices), id: \.self) { index in
        values[index]
    }
}
