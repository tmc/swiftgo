import SwiftUI

func modifiers(_ text: Text) {
  let view = AnyView(text)
  _ = view.opacity(0.5)
  _ = view.offset(x: 2, y: 0)
  _ = view.scaleEffect(1.5)
  _ = view.rotationEffect(.degrees(45))
  _ = view.frame(width: 24, height: 24)
  _ = view.padding(.all, 4)
  _ = view.shadow(color: .red, radius: 3, x: 1, y: 1)
}

@available(macOS 13.0, *)
func textStyle(_ text: Text) {
  let view = AnyView(text)
  _ = view.bold()
  _ = view.italic()
}

@available(macOS 12.0, *)
func foreground(_ text: Text) {
  let color = Color(.sRGB, red: 1, green: 0, blue: 0, opacity: 1)
  _ = AnyView(text).foregroundStyle(color)
}
