; Caller-side declarations of struct initializers, emitted by:
;   xcrun swiftc -emit-module -enable-library-evolution -module-name m f.swift
;   xcrun swiftc -emit-ir -module-name c c.swift -I .
;   xcrun swiftc -emit-ir -enable-library-evolution -module-name m4 f4.swift
; Source fixtures are reproduced in initresult_gate_test.go.
; swiftc: Apple Swift version 6.3.3 (swiftlang-6.3.3.1.3 clang-2100.1.1.101)
declare swiftcc i64 @"$s1m9FrozenOneV1aACSi_tcfC"(i64) #0
declare swiftcc { i64, i64 } @"$s1m10FrozenPairV1a1bACSi_SitcfC"(i64, i64) #0
declare swiftcc void @"$s1m12ResilientOneV1aACSi_tcfC"(ptr noalias sret(%swift.opaque), i64) #0
declare swiftcc void @"$s1m13ResilientPairV1a1bACSi_SitcfC"(ptr noalias sret(%swift.opaque), i64, i64) #0
declare swiftcc void @"$s1m10FrozenFiveV1a1b1c1d1eACSi_S4itcfC"(ptr noalias sret(%T1m10FrozenFiveV) captures(none), i64, i64, i64, i64, i64) #0
declare swiftcc { i64, i64, i64, i64 } @"$s2m410FrozenFourV1a1b1c1dACSi_S3itcfC"(i64, i64, i64, i64) #0
