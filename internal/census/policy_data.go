package census

// M0Policy returns the checked-in M0 classification policy. It is authored
// once for the frozen sibling commit and is part of the frozen artifact:
// editing it without regenerating the manifest makes validation RED.
//
// Disposition rules:
//
//   - direct-now rows are sibling capabilities the checked-in direct SwiftUI
//     package already exercises (swiftui/supported.gen.go, 23 operations).
//   - generic rows name the earliest roadmap milestone, in the section 7
//     dependency order, that supplies the capability's hard generic part.
//     The per-row mapping is published in the manifest so S1-S6 can consume
//     it directly.
//   - go-appkit rows are implemented in Go against AppKit with no Swift ABI.
//   - unresolved-experiment rows are section 10 open questions; they are
//     published, never silently dropped.
func M0Policy() Policy {
	return Policy{
		Groups: map[string]GroupSpec{
			"text-layout": {
				Disposition: DispositionGeneric, Milestone: "B3",
				Dependency: "S1, S2 consume; Text and TextFrom are direct-now",
			},
			"controls-state": {
				Disposition: DispositionGeneric, Milestone: "C2",
				Dependency: "S3 consumes; Button and Toggle are direct-now; state values compose B3, T3",
			},
			"dynamic-collections": {
				Disposition: DispositionGeneric, Milestone: "T1",
				Dependency: "S2 consumes; DynamicView family is direct-now",
			},
			"navigation": {
				Disposition: DispositionGeneric, Milestone: "T2",
				Dependency: "S4 consumes",
			},
			"presentation": {
				Disposition: DispositionGeneric, Milestone: "T2",
				Dependency: "S4 consumes",
			},
			"animation": {
				Disposition: DispositionGeneric, Milestone: "B2",
				Dependency: "S4 consumes; SetAnimated methods on state compose C2",
			},
			"drawing": {
				Disposition: DispositionGeneric, Milestone: "B2",
				Dependency: "S1 consumes; Canvas drawing closure is C1",
			},
			"accessibility": {
				Disposition: DispositionGeneric, Milestone: "B3",
				Dependency: "S5 consumes; trait data",
			},
			"lifecycle": {
				Disposition: DispositionGoAppKit,
				Dependency:  "S5 consumes; Go owns the AppKit run loop",
			},
			"windows": {
				Disposition: DispositionGoAppKit,
				Dependency:  "S5 consumes; Go/AppKit windows and file panels",
			},
			"menus-commands": {
				Disposition: DispositionGoAppKit,
				Dependency:  "S5 consumes; AppKit status items and menus from Go",
			},
			"glass": {
				Disposition: DispositionGeneric, Milestone: "B2",
				Dependency: "S1 consumes; glass modifiers are aggregate-valued calls",
			},
			"webview": {
				Disposition: DispositionGeneric, Milestone: "D2",
				Dependency: "WebKit is Objective-C; typed selector plans and blocks",
			},
			"input": {
				Disposition: DispositionGeneric, Milestone: "C2",
				Dependency: "S3 consumes; gesture callbacks are escaping closures",
			},
			"style": {
				Disposition: DispositionGeneric, Milestone: "B3",
				Dependency: "S1 consumes; style-kind data",
			},
			"settings": {
				Disposition: DispositionGoAppKit,
				Dependency:  "S5 consumes; Go/AppKit settings window",
			},
			"rendering": {
				Disposition: DispositionDirectNow,
				Dependency:  "Host.Snapshot direct op",
			},
			"overlay-charts": {
				Disposition: DispositionGeneric, Milestone: "T1",
				Dependency: "Swift Charts generic mark composition; values compose B3",
			},
			"overlay-charts3d": {
				Disposition: DispositionGeneric, Milestone: "T1",
				Dependency: "Swift Charts 3D generic mark composition",
			},
			"overlay-arkit": {
				Disposition: DispositionGeneric, Milestone: "T2",
				Dependency: "ARKit is Objective-C; SwiftUI hosting view is type-erased",
			},
			"overlay-avkit": {
				Disposition: DispositionGeneric, Milestone: "T2",
				Dependency: "AVKit is Objective-C; SwiftUI hosting view is type-erased",
			},
			"overlay-localauth": {
				Disposition: DispositionGeneric, Milestone: "T2",
				Dependency: "LocalAuthentication is Objective-C; SwiftUI hosting view is type-erased",
			},
			"overlay-quicklook": {
				Disposition: DispositionGeneric, Milestone: "T2",
				Dependency: "QuickLook is Objective-C; SwiftUI hosting view is type-erased",
			},
			"overlay-scenekit": {
				Disposition: DispositionGeneric, Milestone: "T2",
				Dependency: "SceneKit is Objective-C; SwiftUI hosting view is type-erased",
			},
			"overlay-spritekit": {
				Disposition: DispositionGeneric, Milestone: "T2",
				Dependency: "SpriteKit is Objective-C; SwiftUI hosting view is type-erased",
			},
			"overlay-translation": {
				Disposition: DispositionGeneric, Milestone: "T2",
				Dependency: "Translation is a Swift framework; SwiftUI hosting view is type-erased",
			},
			"overlay-workoutkit": {
				Disposition: DispositionGeneric, Milestone: "T2",
				Dependency: "WorkoutKit is a Swift framework; SwiftUI hosting view is type-erased",
			},
		},

		// PackageGroups gives every non-root package its default group. The
		// overlay packages are separate denominators, never folded into root.
		PackageGroups: map[string]string{
			"arkit":       "overlay-arkit",
			"avkit":       "overlay-avkit",
			"charts":      "overlay-charts",
			"charts3d":    "overlay-charts3d",
			"localauth":   "overlay-localauth",
			"quicklook":   "overlay-quicklook",
			"scenekit":    "overlay-scenekit",
			"spritekit":   "overlay-spritekit",
			"translation": "overlay-translation",
			"workoutkit":  "overlay-workoutkit",
		},

		// Families are ordered prefix rules for the root package; the first
		// match wins. More specific families precede the families they would
		// otherwise shadow (ButtonStyle before Button, TextEditor before
		// Text, PickerStyle before Picker).
		Families: []FamilyRule{
			{[]string{"AccessibilityTrait"}, "accessibility"},
			{[]string{"Animation", "AnimatedDynamic", "Transition", "PhaseAnimator"}, "animation"},
			{[]string{"ButtonStyle", "LabelStyle", "ListStyle", "PickerStyle", "TextFieldStyle", "ToggleStyle"}, "style"},
			{[]string{"MenuButtonStyle", "MenuOrder", "ShortcutModifier", "MenuBar", "UpdateMenuBar"}, "menus-commands"},
			{[]string{"Navigation", "TabView", "Toolbar"}, "navigation"},
			{[]string{"PresentationDragIndicator"}, "presentation"},
			{[]string{"Gesture", "Drag", "HoverEffect", "PointerStyle"}, "input"},
			{[]string{"Web"}, "webview"},
			{[]string{"Glass"}, "glass"},
			{[]string{"Window", "OpenWindow", "OpenPanel", "SavePanel"}, "windows"},
			{[]string{"Run", "Err", "Policy", "ActivationPolicy", "Main", "App", "MissingSymbols", "PlaySystemSound", "Available"}, "lifecycle"},
			{[]string{"ControlSize", "SubmitLabel", "TextEditor", "TextField", "SecureField", "Slider", "Stepper", "DatePicker", "ColorPicker", "Progress", "Gauge", "Float", "Picker", "Form", "Link", "ShareLink", "Copy", "Paste", "Toggle", "Button"}, "controls-state"},
			{[]string{"GridItem", "AdaptiveGridItem", "FixedGridItem", "FlexibleGridItem", "Lazy", "NativeTable", "Table", "Outline", "Section", "Dynamic", "SelectableList", "DisclosureGroupView", "List"}, "dynamic-collections"},
			{[]string{"Text", "Font", "Weight", "Edge", "Axis", "HorizontalAlignment", "VerticalAlignment", "TextAlignment", "TextAnchor", "TruncationMode", "UnitPoint", "Frame", "Spacer", "Divider", "GroupBox", "Design", "Scroll", "GeometryReader", "View", "Label", "ZStack", "HStack", "VStack", "EmptyView"}, "text-layout"},
			{[]string{"MeshGradient", "LinearGradient", "RadialGradient", "Gradient", "Canvas", "Circle", "Capsule", "Rectangle", "RoundedRectangle", "Path", "Image", "AsyncImage", "Color", "RGB", "RGBA", "ShapeView", "ContentMode", "SymbolRenderingMode"}, "drawing"},
		},

		// Exact rows override the families. The direct-now set is the
		// sibling surface of the 23 checked-in direct operations; the
		// go-appkit set is the Go/AppKit lifecycle surface; the state rows
		// name the supplying generic milestone for two-way Binding work.
		Exact: map[string]RowSpec{
			// direct-now: sibling names with a checked-in direct operation.
			"root.Button":           {Group: "controls-state", Disposition: DispositionDirectNow},
			"root.Text":             {Group: "text-layout", Disposition: DispositionDirectNow},
			"root.TextFrom":         {Group: "text-layout", Disposition: DispositionDirectNow},
			"root.Toggle":           {Group: "controls-state", Disposition: DispositionDirectNow},
			"root.VStack":           {Group: "text-layout", Disposition: DispositionDirectNow},
			"root.HStack":           {Group: "text-layout", Disposition: DispositionDirectNow},
			"root.Spacer":           {Group: "text-layout", Disposition: DispositionDirectNow},
			"root.NewIntState":      {Group: "controls-state", Disposition: DispositionDirectNow},
			"root.IntState":         {Group: "controls-state", Disposition: DispositionDirectNow},
			"root.NewBoolState":     {Group: "controls-state", Disposition: DispositionDirectNow},
			"root.BoolState":        {Group: "controls-state", Disposition: DispositionDirectNow},
			"root.DynamicView":      {Group: "dynamic-collections", Disposition: DispositionDirectNow},
			"root.DynamicBoolView":  {Group: "dynamic-collections", Disposition: DispositionDirectNow},
			"root.DynamicFloatView": {Group: "dynamic-collections", Disposition: DispositionDirectNow},
			"root.RenderPNG":        {Group: "rendering", Disposition: DispositionDirectNow},

			// go-appkit: Go/AppKit lifecycle and AppKit-only utilities.
			"root.Main":                 {Group: "lifecycle", Disposition: DispositionGoAppKit},
			"root.Run":                  {Group: "lifecycle", Disposition: DispositionGoAppKit},
			"root.RunMenuBar":           {Group: "lifecycle", Disposition: DispositionGoAppKit},
			"root.RunWithMenuBar":       {Group: "lifecycle", Disposition: DispositionGoAppKit},
			"root.OpenWindow":           {Group: "windows", Disposition: DispositionGoAppKit},
			"root.App":                  {Group: "lifecycle", Disposition: DispositionGoAppKit},
			"root.WindowConfig":         {Group: "windows", Disposition: DispositionGoAppKit},
			"root.OpenPanel":            {Group: "windows", Disposition: DispositionGoAppKit},
			"root.OpenPanelOptions":     {Group: "windows", Disposition: DispositionGoAppKit},
			"root.SavePanel":            {Group: "windows", Disposition: DispositionGoAppKit},
			"root.SavePanelOptions":     {Group: "windows", Disposition: DispositionGoAppKit},
			"root.SettingsConfig":       {Group: "settings", Disposition: DispositionGoAppKit},
			"root.ClipboardWriteString": {Group: "controls-state", Disposition: DispositionGoAppKit},
			"root.CopyText":             {Group: "controls-state", Disposition: DispositionGoAppKit},
			"root.PlaySystemSound":      {Group: "lifecycle", Disposition: DispositionGoAppKit},
			"root.MissingSymbols":       {Group: "lifecycle", Disposition: DispositionGoAppKit},
			"root.Available":            {Group: "lifecycle", Disposition: DispositionGoAppKit},

			// unresolved-experiment: section 10 question 1. ViewFromPointer
			// fabricates a SwiftUI View from a foreign pointer; no public
			// SwiftUI declaration closure exists, so no-bridge parity may
			// require a new Swift View conformance, which section 9 forbids.
			"root.ViewFromPointer": {Group: "text-layout", Disposition: DispositionUnresolved},

			// Menu and MenuView take Viewable content (a SwiftUI Menu takes
			// a @ViewBuilder closure): type-erased composition plus a
			// non-escaping content closure.
			"root.Menu":     {Group: "menus-commands", Disposition: DispositionGeneric, Milestone: "T2"},
			"root.MenuView": {Group: "menus-commands", Disposition: DispositionGeneric, Milestone: "T2"},

			// Two-way state classes and their constructors. Int and Bool
			// are the direct Binding operations; the rest need generic
			// Binding closures (C2) over B3 value representations.
			"root.NewFloatState":         {Group: "controls-state", Disposition: DispositionGeneric, Milestone: "C2"},
			"root.FloatState":            {Group: "controls-state", Disposition: DispositionGeneric, Milestone: "C2"},
			"root.NewStringState":        {Group: "controls-state", Disposition: DispositionGeneric, Milestone: "C2"},
			"root.StringState":           {Group: "controls-state", Disposition: DispositionGeneric, Milestone: "C2"},
			"root.NewDateState":          {Group: "controls-state", Disposition: DispositionGeneric, Milestone: "C2"},
			"root.DateState":             {Group: "controls-state", Disposition: DispositionGeneric, Milestone: "C2"},
			"root.NewColorState":         {Group: "controls-state", Disposition: DispositionGeneric, Milestone: "C2"},
			"root.ColorState":            {Group: "controls-state", Disposition: DispositionGeneric, Milestone: "C2"},
			"root.NewTextSelectionState": {Group: "controls-state", Disposition: DispositionGeneric, Milestone: "C2"},
			"root.TextSelectionState":    {Group: "controls-state", Disposition: DispositionGeneric, Milestone: "C2"},
			"root.NewNamespace":          {Group: "controls-state", Disposition: DispositionGeneric, Milestone: "C2"},
			"root.Namespace":             {Group: "controls-state", Disposition: DispositionGeneric, Milestone: "C2"},
			"root.NewFocusNamespace":     {Group: "controls-state", Disposition: DispositionGeneric, Milestone: "C2"},
			"root.FocusNamespace":        {Group: "controls-state", Disposition: DispositionGeneric, Milestone: "C2"},

			// Canvas drawing ops are the non-escaping drawing closure
			// context (C1) over aggregate Color/Path values (B2).
			"root.NewCanvasState": {Group: "drawing", Disposition: DispositionGeneric, Milestone: "C1"},
			"root.CanvasState":    {Group: "drawing", Disposition: DispositionGeneric, Milestone: "C1"},
			"root.NewCanvasOps":   {Group: "drawing", Disposition: DispositionGeneric, Milestone: "C1"},
			"root.CanvasOps":      {Group: "drawing", Disposition: DispositionGeneric, Milestone: "C1"},
			"root.NewPath":        {Group: "drawing", Disposition: DispositionGeneric, Milestone: "B2"},
			"root.Path":           {Group: "drawing", Disposition: DispositionGeneric, Milestone: "B2"},

			// WebKit is an Objective-C framework; the WebPage handle is the
			// D2 typed-selector surface.
			"root.NewWebPage":    {Group: "webview", Disposition: DispositionGeneric, Milestone: "D2"},
			"root.NewWebPageURL": {Group: "webview", Disposition: DispositionGeneric, Milestone: "D2"},
			"root.WebPage":       {Group: "webview", Disposition: DispositionGeneric, Milestone: "D2"},

			// Overlay availability probes are Go-side bridge checks.
			"arkit.Available":       {Group: "overlay-arkit", Disposition: DispositionGoAppKit},
			"arkit.Err":             {Group: "overlay-arkit", Disposition: DispositionGoAppKit},
			"avkit.Available":       {Group: "overlay-avkit", Disposition: DispositionGoAppKit},
			"avkit.Err":             {Group: "overlay-avkit", Disposition: DispositionGoAppKit},
			"charts.Available":      {Group: "overlay-charts", Disposition: DispositionGoAppKit},
			"charts.Err":            {Group: "overlay-charts", Disposition: DispositionGoAppKit},
			"charts3d.Available":    {Group: "overlay-charts3d", Disposition: DispositionGoAppKit},
			"charts3d.Err":          {Group: "overlay-charts3d", Disposition: DispositionGoAppKit},
			"localauth.Available":   {Group: "overlay-localauth", Disposition: DispositionGoAppKit},
			"localauth.Err":         {Group: "overlay-localauth", Disposition: DispositionGoAppKit},
			"quicklook.Available":   {Group: "overlay-quicklook", Disposition: DispositionGoAppKit},
			"quicklook.Err":         {Group: "overlay-quicklook", Disposition: DispositionGoAppKit},
			"scenekit.Available":    {Group: "overlay-scenekit", Disposition: DispositionGoAppKit},
			"scenekit.Err":          {Group: "overlay-scenekit", Disposition: DispositionGoAppKit},
			"spritekit.Available":   {Group: "overlay-spritekit", Disposition: DispositionGoAppKit},
			"spritekit.Err":         {Group: "overlay-spritekit", Disposition: DispositionGoAppKit},
			"translation.Available": {Group: "overlay-translation", Disposition: DispositionGoAppKit},
			"translation.Err":       {Group: "overlay-translation", Disposition: DispositionGoAppKit},
			"workoutkit.Available":  {Group: "overlay-workoutkit", Disposition: DispositionGoAppKit},
			"workoutkit.Err":        {Group: "overlay-workoutkit", Disposition: DispositionGoAppKit},
		},

		// MilestoneOrder is a linear extension of the roadmap dependency
		// graph (section 7), used to derive example dispositions from their
		// references: an example's disposition is the referenced capability
		// with the highest rank.
		MilestoneOrder: []string{"B1", "B2", "B3", "B4", "D1", "D2", "T1", "T2", "T3", "C1", "C2", "A1", "A2", "G1", "G2"},

		// ExampleGroups is the curated primary behavior area of each
		// example, aligned with the roadmap section 5.3 areas. The
		// disposition of each example is still derived mechanically from
		// its referenced capabilities.
		ExampleGroups: map[string]string{
			"accessibility":      "accessibility",
			"animation":          "animation",
			"benchview":          "rendering",
			"calculator":         "controls-state",
			"charts":             "overlay-charts",
			"color-lab":          "drawing",
			"counter":            "controls-state",
			"dark-light":         "text-layout",
			"dashboard":          "controls-state",
			"dynamic-list":       "dynamic-collections",
			"form":               "controls-state",
			"glass":              "glass",
			"hello-world":        "text-layout",
			"kanban":             "dynamic-collections",
			"layout":             "text-layout",
			"markdown-editor":    "controls-state",
			"menu-bar":           "menus-commands",
			"multi-window":       "windows",
			"music-player":       "controls-state",
			"password-generator": "controls-state",
			"pomodoro":           "controls-state",
			"quicklook-preview":  "overlay-quicklook",
			"quiz":               "controls-state",
			"settings":           "settings",
			"system-monitor":     "drawing",
			"tabs":               "navigation",
			"timer":              "controls-state",
			"video-player":       "overlay-avkit",
			"web-browser":        "webview",
		},
	}
}
