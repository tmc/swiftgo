package main

import (
	"strings"
	"unicode"
)

// unwrapShapeContext removes only the recursive context prefixes emitted by
// swiftgen/shape.go. The separator is a top-level colon: dictionary and tuple
// type colons belong to the type, while a new diagnostic clause does not.
func unwrapShapeContext(reason string) (string, bool) {
	head, body := "", reason
	if strings.HasPrefix(body, "parameter ") || strings.HasPrefix(body, "result type ") {
		if n := strings.Index(body, "\": "); n >= 0 {
			head, body = body[:n+3], body[n+3:]
		}
	}
	for {
		prefix := ""
		for _, candidate := range []string{"variadic of ", "array element ", "optional payload ", "dictionary key ", "dictionary value ", "set element "} {
			if strings.HasPrefix(body, candidate) {
				prefix = candidate
				break
			}
		}
		if prefix == "" {
			return head + body, true
		}
		rest := body[len(prefix):]
		end := -1
		var stack []rune
		for i, r := range rest {
			switch r {
			case '\n', ';':
				return "", false
			case '(', '[', '<':
				stack = append(stack, r)
			case ')', ']', '>':
				if r == '>' && i > 0 && rest[i-1] == '-' {
					continue
				}
				if len(stack) == 0 {
					return "", false
				}
				open := stack[len(stack)-1]
				if !(open == '(' && r == ')' || open == '[' && r == ']' || open == '<' && r == '>') {
					return "", false
				}
				stack = stack[:len(stack)-1]
			case ':':
				if len(stack) == 0 {
					end = i
				}
			}
			if end >= 0 {
				break
			}
		}
		if end < 0 || !strings.HasPrefix(rest[end:], ": ") || !validReasonType(rest[:end]) {
			return "", false
		}
		body = rest[end+2:]
	}
}

// reasonType recognizes the type spellings used in shape-context diagnostics.
// Unknown syntax is deliberately unclassified rather than treated as prose in
// an unrestricted type slot. This does not decide whether a type is bindable.
type reasonType struct {
	tokens []string
	next   int
}

func validReasonType(s string) bool {
	var tokens []string
	runes := []rune(s)
	for i := 0; i < len(runes); {
		r := runes[i]
		if unicode.IsSpace(r) {
			i++
			continue
		}
		if unicode.IsLetter(r) || r == '_' {
			start := i
			i++
			for i < len(runes) && (unicode.IsLetter(runes[i]) || unicode.IsDigit(runes[i]) || runes[i] == '_') {
				i++
			}
			tokens = append(tokens, string(runes[start:i]))
			continue
		}
		if r == '-' && i+1 < len(runes) && runes[i+1] == '>' {
			tokens = append(tokens, "->")
			i += 2
			continue
		}
		if r == '.' && i+2 < len(runes) && runes[i+1] == '.' && runes[i+2] == '.' {
			tokens = append(tokens, "...")
			i += 3
			continue
		}
		if !strings.ContainsRune(".<>[](),:?!&@~", r) {
			return false
		}
		tokens = append(tokens, string(r))
		i++
	}
	p := reasonType{tokens: tokens}
	return p.typ() && p.next == len(tokens)
}
func (p *reasonType) peek() string {
	if p.next == len(p.tokens) {
		return ""
	}
	return p.tokens[p.next]
}
func (p *reasonType) take(s string) bool {
	if p.peek() != s {
		return false
	}
	p.next++
	return true
}
func reasonIdentifier(s string) bool {
	for _, r := range s {
		return unicode.IsLetter(r) || r == '_'
	}
	return false
}
func (p *reasonType) typ() bool {
	for {
		switch p.peek() {
		case "any", "some", "inout", "borrowing", "consuming", "sending", "isolated", "__shared", "__owned", "repeat", "each":
			p.next++
			continue
		}
		if p.take("@") {
			attribute := p.peek()
			switch attribute {
			case "Sendable", "escaping", "autoclosure", "convention":
			default:
				return false
			}
			p.next++
			if attribute == "convention" {
				if !p.take("(") {
					return false
				}
				switch p.peek() {
				case "c", "block", "swift", "thin":
				default:
					return false
				}
				p.next++
				if !p.take(")") {
					return false
				}
			}
			continue
		}
		break
	}
	p.take("~")
	switch {
	case p.take("("):
		if !p.take(")") {
			for {
				if p.next+1 < len(p.tokens) && reasonIdentifier(p.peek()) && p.tokens[p.next+1] == ":" {
					p.next += 2
				}
				if !p.typ() {
					return false
				}
				if p.take(")") {
					break
				}
				if !p.take(",") {
					return false
				}
			}
		}
	case p.take("["):
		if !p.typ() {
			return false
		}
		if p.take(":") && !p.typ() {
			return false
		}
		if !p.take("]") {
			return false
		}
	default:
		if !reasonIdentifier(p.peek()) {
			return false
		}
		p.next++
	}
	for {
		switch {
		case p.take("."):
			if !reasonIdentifier(p.peek()) {
				return false
			}
			p.next++
		case p.take("<"):
			for {
				if !p.typ() {
					return false
				}
				if p.take(">") {
					break
				}
				if !p.take(",") {
					return false
				}
			}
		case p.take("?"), p.take("!"), p.take("..."):
		default:
			goto effects
		}
	}
effects:
	if p.take("&") {
		return p.typ()
	}
	hasEffect := false
	for p.peek() == "async" || p.peek() == "throws" || p.peek() == "rethrows" {
		hasEffect = true
		effect := p.peek()
		p.next++
		if effect == "throws" && p.take("(") {
			if !p.typ() || !p.take(")") {
				return false
			}
		}
	}
	if p.take("->") {
		return p.typ()
	}
	return !hasEffect
}
