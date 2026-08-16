package swiftinterface

import "strings"

// This file reads a declaration's generic signature out of the line that
// spells it: the type parameters the declaration and its enclosing
// declarations declare, the requirements those parameters carry, the generic
// arguments applied at each use site, and the dependent member types named
// anywhere in it.
//
// Nothing here honours a requirement. Reading one is what lets Classify say
// which requirement kind stopped a caller instead of saying "generic
// signature" to all of them; forming the substitution and acquiring the
// witness table a requirement stands for is not done anywhere.
//
// The parser reads one line at a time, so two limits are structural rather
// than incidental, and both are disclosed by a field rather than guessed at:
//
//   - An extension of a generic type does not spell its type parameters.
//     "extension A.Box : A.P where T : A.Q" names T without saying it is the
//     first parameter of Box, so a member's own parameters cannot be given
//     their Swift depth. [Decl.GenericContextUnread] records that.
//   - "T : C" and "T : P" are the same syntax. Which one is a superclass
//     constraint depends on whether C is a class, which is not on the line.
//     [resolveSuperclassRequirements] answers it for a class the same file
//     declares and leaves the rest read as conformance.

// RequirementKind names what a generic requirement constrains. Each kind has
// its own unblock path, which is why they are separate: a conformance needs a
// witness table, a same-type constraint needs a substitution map, a layout
// constraint needs the layout, and a superclass constraint needs class
// metadata.
type RequirementKind string

const (
	// RequirementConformance is "T : P". Calling the declaration means
	// passing the witness table for that conformance beside the metadata.
	RequirementConformance RequirementKind = "conformance"
	// RequirementSameType is "T == U", which identifies two types in the
	// signature. It is also the shape a dependent member takes on the left,
	// as in "S.Element == Swift.UInt8".
	RequirementSameType RequirementKind = "same-type"
	// RequirementLayout is "T : AnyObject": a constraint on the
	// parameter's layout rather than on any protocol it conforms to.
	RequirementLayout RequirementKind = "layout"
	// RequirementSuperclass is "T : C" where C is a class. It is spelled
	// exactly like a conformance and is told apart only by resolving C.
	RequirementSuperclass RequirementKind = "superclass"
)

// Requirement is one requirement of a generic signature, as the interface
// spelled it. Subject and Object are kept verbatim: they are what a refusal
// quotes back, and re-spelling them would report a constraint the interface
// does not contain.
type Requirement struct {
	Kind    RequirementKind
	Subject string
	Object  string
	// Inline records that the requirement was spelled inside the generic
	// parameter list, as "<S : Swift.Sequence>", rather than in a where
	// clause. The two are the same constraint and are not the same text,
	// and a caller re-emitting the signature needs to know which it was.
	Inline bool
}

// String spells the requirement the way the interface does.
func (r Requirement) String() string {
	op := " : "
	if r.Kind == RequirementSameType {
		op = " == "
	}
	return r.Subject + op + r.Object
}

// GenericParam is one type parameter in scope for a declaration.
type GenericParam struct {
	Name string
	// Depth counts the enclosing generic contexts: a parameter of the
	// declaration itself sits one deeper than the innermost enclosing
	// declaration that declares any, and zero when none does. It is Swift's
	// depth, the one a mangled parameter τ_d_i carries.
	Depth int
	// Index is the parameter's position in the list that declares it.
	Index int
	// Inherited records that an enclosing declaration declared the
	// parameter, not this one.
	Inherited bool
}

// SubstitutionSite names where in a declaration a generic argument list was
// applied.
type SubstitutionSite string

const (
	SubstitutionParam  SubstitutionSite = "param"
	SubstitutionResult SubstitutionSite = "result"
)

// Substitution is one bound generic type at a use site: the generic type and
// the arguments applied to it, as written. "Swift.Set<Swift.Int>" as the first
// parameter is Generic "Swift.Set" with one argument.
//
// A nested application is recorded as its own Substitution at the same site,
// outermost first, so "Swift.Array<Swift.Set<Swift.Int>>" is two.
type Substitution struct {
	Site  SubstitutionSite
	Index int
	// Generic is the type the arguments were applied to, without them.
	Generic string
	// Arguments are the generic arguments, in order, as written.
	Arguments []string
}

// DependentMember is a type written as a member of a type parameter, such as
// "T.Element" or "T.Iterator.Element". Only a type rooted at a parameter in
// scope is one: "Swift.Int" is a qualified name and names no member of
// anything the signature abstracts over.
type DependentMember struct {
	// Base is the type parameter the member is rooted at.
	Base string
	// Path is the member names, outermost first: "T.Iterator.Element" has
	// Base "T" and Path {"Iterator", "Element"}.
	Path []string
}

// String spells the dependent member the way the interface does.
func (m DependentMember) String() string {
	return m.Base + "." + strings.Join(m.Path, ".")
}

// findTop reports the index of sub in s at bracket nesting depth zero, or -1.
// A '>' closing an arrow is not a bracket, the same exception splitTop makes.
func findTop(s, sub string) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		if depth == 0 && strings.HasPrefix(s[i:], sub) {
			return i
		}
		switch s[i] {
		case '(', '[', '<':
			depth++
		case ')', ']':
			if depth > 0 {
				depth--
			}
		case '>':
			if i > 0 && s[i-1] == '-' {
				continue
			}
			if depth > 0 {
				depth--
			}
		}
	}
	return -1
}

// matchAngle returns the index of the '>' closing the '<' at open, or -1.
func matchAngle(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '<':
			depth++
		case '>':
			if i > 0 && s[i-1] == '-' {
				continue
			}
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// isIdentifier reports whether s is a plain Swift identifier. A generic
// parameter is one; an operator name, a parameter pack spelled "each T" and a
// qualified name are not.
func isIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isIdentByte(s[i]) {
			return false
		}
	}
	return !(s[0] >= '0' && s[0] <= '9')
}

// whereClause returns the requirements text of a declaration line's where
// clause, or the empty string when it states none.
//
// Only a top-level " where " is a where clause. A .swiftinterface prints
// "@_specialize(exported: false, kind: full, where T == Swift.Int64)", which
// spells one inside an attribute's parentheses; reading that as a requirement
// reads an optimization hint the compiler emitted as a constraint the
// declaration states.
func whereClause(line string) string {
	i := findTop(line, " where ")
	if i == -1 {
		return ""
	}
	clause := line[i+len(" where "):]
	if j := findTop(clause, "{"); j != -1 {
		clause = clause[:j]
	}
	return strings.TrimSpace(clause)
}

// parseRequirements reads a where clause into its requirements, in the order
// the clause spells them. Order is the order a refusal reports, so a signature
// with two requirements always names the same one.
func parseRequirements(clause string) []Requirement {
	var out []Requirement
	for _, part := range splitTop(clause, ',') {
		if r, ok := parseRequirement(strings.TrimSpace(part)); ok {
			out = append(out, r)
		}
	}
	return out
}

// parseRequirement reads one requirement. It reports false for text that
// states none, so a malformed clause contributes nothing rather than a
// requirement with an empty side.
func parseRequirement(s string) (Requirement, bool) {
	if i := findTop(s, "=="); i != -1 {
		subject, object := strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+2:])
		if subject == "" || object == "" {
			return Requirement{}, false
		}
		return Requirement{Kind: RequirementSameType, Subject: subject, Object: object}, true
	}
	if i := findTop(s, ":"); i != -1 {
		subject, object := strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+1:])
		if subject == "" || object == "" {
			return Requirement{}, false
		}
		return Requirement{Kind: constraintKind(object), Subject: subject, Object: object}, true
	}
	return Requirement{}, false
}

// constraintKind reads what the right side of a "T : X" requirement
// constrains. AnyObject is the layout constraint a .swiftinterface spells;
// everything else is read as a conformance here, and
// resolveSuperclassRequirements re-reads the ones naming a class the same file
// declares.
func constraintKind(object string) RequirementKind {
	switch strings.TrimSpace(object) {
	case "AnyObject", "Swift.AnyObject":
		return RequirementLayout
	}
	return RequirementConformance
}

// genericList is what a declaration's spelling says about its generic
// parameter list.
type genericList struct {
	// base is the spelling with the list removed. It is empty for a bare
	// list, which is how an initializer spells one.
	base string
	// has records that a generic parameter list is present at all.
	has bool
	// read records that every parameter in that list was enumerated. A list
	// this parser does not read — a parameter pack "<each T>", or a name
	// that is itself an angle bracket, as the operator "<" is — leaves it
	// false. "Not read" is not "none": a declaration with no type
	// parameters and one whose type parameters were not read are different
	// answers, and only the first one is a fact.
	read   bool
	params []string
	reqs   []Requirement
}

// parseGenericList splits a declaration's spelling into the name and the
// generic parameter list that follows it, reading the constraints spelled
// inside the list as inline requirements. It accepts a bare list, "<T>", with
// no name in front of it.
func parseGenericList(s string) genericList {
	s = strings.TrimSpace(s)
	open := strings.Index(s, "<")
	if open == -1 {
		return genericList{base: s}
	}
	g := genericList{base: strings.TrimSpace(s[:open]), has: true}
	if g.base != "" && !isIdentifier(g.base) {
		return g
	}
	end := matchAngle(s, open)
	if end == -1 || strings.TrimSpace(s[end+1:]) != "" {
		return g
	}
	inner := strings.TrimSpace(s[open+1 : end])
	if inner == "" {
		return g
	}
	var params []string
	var reqs []Requirement
	for _, field := range splitTop(inner, ',') {
		field = strings.TrimSpace(field)
		param := field
		if i := findTop(field, ":"); i != -1 {
			param = strings.TrimSpace(field[:i])
			object := strings.TrimSpace(field[i+1:])
			if object == "" {
				return g
			}
			reqs = append(reqs, Requirement{
				Kind:    constraintKind(object),
				Subject: param,
				Object:  object,
				Inline:  true,
			})
		}
		if !isIdentifier(param) {
			return g
		}
		params = append(params, param)
	}
	g.read, g.params, g.reqs = true, params, reqs
	return g
}

// nominalHead is a nominal declaration's name and generic parameter list, cut
// off from the inheritance clause, the where clause and the opening brace that
// may follow. The cut is at top level, so a constraint inside the list, as
// "Box<T : P>", is not mistaken for an inheritance clause.
func nominalHead(rest string) string {
	rest = strings.TrimSpace(rest)
	for _, sep := range []string{" where ", "{", ":"} {
		if i := findTop(rest, sep); i != -1 {
			rest = rest[:i]
		}
	}
	return strings.TrimSpace(rest)
}

// substitutionsOf records every bound generic type in typ, outermost first and
// left to right.
//
// The whole spelling is scanned rather than just its head. A generic type
// applied inside a function type's parameter, a tuple element, or another
// generic's arguments is a use site too, and a scan that only read the head
// would find no substitution at all in
// "(Swift.UnsafePointer<System.CInterop.PlatformChar>) throws -> Result".
//
// Sugar is not an application: the interface prints an Array as "[Output]" and
// an Optional as "T?", and neither spells the generic it stands for.
func substitutionsOf(site SubstitutionSite, index int, typ string) []Substitution {
	var out []Substitution
	for i := 0; i < len(typ); i++ {
		if typ[i] != '<' {
			continue
		}
		end := matchAngle(typ, i)
		if end == -1 {
			// An unmatched bracket is not an argument list, and
			// nothing after it can be read as one either.
			break
		}
		j := i
		for j > 0 && (isIdentByte(typ[j-1]) || typ[j-1] == '.') {
			j--
		}
		if j == i {
			continue
		}
		var args []string
		for _, a := range splitTop(typ[i+1:end], ',') {
			args = append(args, strings.TrimSpace(a))
		}
		out = append(out, Substitution{Site: site, Index: index, Generic: typ[j:i], Arguments: args})
	}
	return out
}

// dependentMembersOf records every dependent member type in typ, in the order
// typ spells them.
//
// A member is dependent only when its root names a parameter in params:
// "Swift.Int" is a qualified name, and reading it as a member of a type named
// Swift would make every stdlib type dependent. "T.Type" and "T.Protocol" are
// not members either: they are the metatype spellings, written as a member and
// naming no associated type, so the trailing component is dropped and "T.Type"
// contributes nothing while "T.Element.Type" contributes T.Element.
func dependentMembersOf(typ string, params map[string]bool) []DependentMember {
	var out []DependentMember
	for _, word := range typeWords(typ) {
		parts := strings.Split(word, ".")
		if n := len(parts); n > 1 && (parts[n-1] == "Type" || parts[n-1] == "Protocol") {
			parts = parts[:n-1]
		}
		if len(parts) < 2 || !params[parts[0]] {
			continue
		}
		out = append(out, DependentMember{Base: parts[0], Path: parts[1:]})
	}
	return out
}

// typeWords splits a type spelling into the dotted names it contains, dropping
// the punctuation that separates them.
func typeWords(typ string) []string {
	var out []string
	start := -1
	for i := 0; i <= len(typ); i++ {
		if i < len(typ) && (isIdentByte(typ[i]) || typ[i] == '.') {
			if start == -1 {
				start = i
			}
			continue
		}
		if start != -1 {
			out = append(out, typ[start:i])
			start = -1
		}
	}
	return out
}

// appendDependentMembers appends the dependent members of typ that are not
// already recorded. A signature names the same member in the requirement and
// in the parameter it constrains, and recording it twice would report two.
func appendDependentMembers(out []DependentMember, typ string, params map[string]bool) []DependentMember {
	for _, m := range dependentMembersOf(typ, params) {
		seen := false
		for _, have := range out {
			if have.String() == m.String() {
				seen = true
				break
			}
		}
		if !seen {
			out = append(out, m)
		}
	}
	return out
}

// resolveSuperclassRequirements re-reads the conformance requirements whose
// right side names a class the same file declares, which are superclass
// requirements written in the conformance syntax. A class declared in another
// module is not on any line of this file, so a requirement naming one stays
// read as a conformance: both are refused, and the refusal names the kind that
// was read rather than one that was guessed.
func resolveSuperclassRequirements(decls []Decl, module string) {
	classes := make(map[string]bool)
	for _, d := range decls {
		if d.Kind != KindClass {
			continue
		}
		name := parseGenericList(d.Name).base
		if name == "" {
			continue
		}
		classes[name] = true
		if module != "" {
			classes[module+"."+name] = true
		}
	}
	if len(classes) == 0 {
		return
	}
	for i := range decls {
		for j, r := range decls[i].GenericRequirements {
			if r.Kind == RequirementConformance && classes[r.Object] {
				decls[i].GenericRequirements[j].Kind = RequirementSuperclass
			}
		}
	}
}

// unhonouredRequirement reports the first requirement of a declaration's own
// generic signature, which is the one that stops a caller. No requirement kind
// is honoured: nothing forms a substitution map, acquires a witness table,
// reads a layout constraint or resolves class metadata, so the first one read
// is the answer. Order is the order the interface spells them, inline
// constraints before the where clause, so the answer does not depend on which
// requirement the reader happened to look at first.
func unhonouredRequirement(d *Decl) (Requirement, bool) {
	if len(d.GenericRequirements) == 0 {
		return Requirement{}, false
	}
	return d.GenericRequirements[0], true
}

// requirementReason is the refusal for a requirement kind. Each names the kind
// that stopped the caller and what is missing for it, because the kinds have
// separate unblock paths and one message for all four would say only that the
// declaration was generic.
func requirementReason(r Requirement) string {
	switch r.Kind {
	case RequirementSameType:
		return "same-type requirement " + r.String() + "; no substitution map is formed"
	case RequirementLayout:
		return "layout requirement " + r.String() + "; no layout constraint is read"
	case RequirementSuperclass:
		return "superclass requirement " + r.String() + "; no class metadata is resolved"
	}
	return "conformance requirement " + r.String() + "; no witness table is acquired"
}
