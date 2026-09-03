package ast

// DefaultRules holds the list of rules to apply during translation.
var DefaultRules []Rule

// UseSafeOps controls whether to generate safe (error-returning) operations
// instead of panic methods (Must*). Default is false to preserve existing behavior.
var UseSafeOps bool

// RegisterRules adds multiple rules to the default registry.
func RegisterRules(rules []Rule) {
	DefaultRules = append(DefaultRules, rules...)
}
