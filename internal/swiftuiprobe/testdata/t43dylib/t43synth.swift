// T-DYLIB stage-0 fixture: user type + metatype accessor. The conformance
// record itself is HAND-AUTHORED in t43record.s — that hand-authoring is the
// experiment (docs/specs/tdylib-stage0-2026-08-24.md).
public final class T43Synth {
    public init() {}
}

@_cdecl("T43SynthMeta")
public func T43SynthMeta() -> UnsafeMutableRawPointer {
    unsafeBitCast(T43Synth.self, to: UnsafeMutableRawPointer.self)
}
