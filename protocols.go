package swiftgo

// Equatable mirrors Swift's Equatable protocol using a Go 1.26+
// self-referential type constraint.
//
// Generated Swift wrapper types implement Equal against their own concrete
// type so generic Go functions can require value equality without runtime
// type assertions.
type Equatable[Self Equatable[Self]] interface {
	Equal(other Self) (bool, error)
}

// Comparable mirrors Swift's Comparable protocol using a Go 1.26+
// self-referential type constraint.
type Comparable[Self Comparable[Self]] interface {
	Equatable[Self]
	LessThan(other Self) (bool, error)
}

// Hashable mirrors Swift's Hashable protocol using a Go 1.26+
// self-referential type constraint.
type Hashable[Self Hashable[Self]] interface {
	Equatable[Self]
	HashValue() (int, error)
}
