// Hand-authored __swift5_protocols section: TWO records.
//   POSITIVE: T43Synth -> View ($s7SwiftUI4ViewMp, shared cache ~4GB away)
//   NEGATIVE: T43Synth -> CustomStringConvertible ($sSlMp, also shared cache)
// The POSITIVE protocol field is an EXTERNAL reference into the dyld shared
// cache — whether the linker emits a load-time bind for it (discovery works)
// or resolves it locally/fails (mechanism named) is precisely the experiment.
//
// Record layout (all rel32 fields relative to themselves):
//   +0  record:  rel32 -> descriptor
//   descriptor:  +0 rel32 protocol; +4 rel32 TypeRef; +8 rel32 table;
//                +12 flags (TypeReferenceKind = DirectTypeDescriptor = 0)
//   table:       +0 desc-word; then one slot per requirement (poisoned)

.section __TEXT,__swift5_protocols,regular
.align 3
.globl _T43RecordBase
_T43RecordBase:

// ---- POSITIVE record: T43Synth -> View ----
L_pos_rec:
  .long L_pos_desc - L_pos_rec
L_pos_desc:
  .long _$s7SwiftUI4ViewMp - L_pos_desc + 0     // protocol (external)
  .long L_synth_mn - L_pos_desc + 4             // TypeRef -> nominal descriptor
  .long L_pos_table - L_pos_desc + 8            // witness table
  .long 0                                       // flags: kind 0 << 3
L_synth_mn:
  .long _$s9t42synth8T43SynthCMn - L_synth_mn   // internal, same dylib
L_pos_table:
  .quad L_pos_desc
  .quad 0xdead0001
  .quad 0xdead0002
  .quad 0xdead0003
  .quad 0xdead0004
  .quad 0xdead0005
  .quad 0xdead0006

// ---- NEGATIVE record: T43Synth -> CustomStringConvertible ----
L_neg_rec:
  .long L_neg_desc - L_neg_rec
L_neg_desc:
  .long _$sSlMp - L_neg_desc + 0                // WRONG protocol on purpose
  .long L_synth_mn - L_neg_desc + 4             // same TypeRef
  .long L_neg_table - L_neg_desc + 8
  .long 0
L_neg_table:
  .quad L_neg_desc
  .quad 0xfeed0001
  .quad 0xfeed0002
  .quad 0xfeed0003
  .quad 0xfeed0004
  .quad 0xfeed0005
  .quad 0xfeed0006
