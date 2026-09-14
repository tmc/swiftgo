# Calendar.RecurrenceRule.End.description boundary

The Foundation census now admits `Foundation.ext:Calendar.RecurrenceRule.End.description.getter`.
The declaration previously carried `unmeasured: property; no accessor symbol is mangled or called`,
but the generated package already had the resolved symbol
`$s10Foundation8CalendarV14RecurrenceRuleV3EndV11descriptionSSvg`, an owned
`CalendarRecurrenceRuleEnd` wrapper, and the static `never` factory needed to construct it.

The admission is deliberately exact: it applies only to the Foundation extension's get-only
`String` `description` property. The native gate constructs and describes the `never` value,
checks repeated close and foreign-handle behavior, and fails closed when the accessor symbol is
removed. It does not generalize to the other `Calendar.RecurrenceRule.End` extension members,
whose conformance and construction paths remain refused.

