package ast

import (
	"strings"
	"testing"
)

func TestActorParsing(t *testing.T) {
	swiftCode := `
public actor ModelContainer {
    let model: Model
    let tokenizer: Tokenizer
    var state: Int
}
`

	l := NewExtLexer(swiftCode)
	p := NewParser(l)
	file := p.ParseFile()

	if len(file.Actors) != 1 {
		t.Fatalf("expected 1 actor, got %d", len(file.Actors))
	}

	actor := file.Actors[0]
	if actor.Name.Name != "ModelContainer" {
		t.Errorf("expected actor name 'ModelContainer', got '%s'", actor.Name.Name)
	}

	if actor.Access != AccessPublic {
		t.Errorf("expected public access, got %v", actor.Access)
	}

	if len(actor.Members) != 3 {
		t.Errorf("expected 3 members, got %d", len(actor.Members))
	}
}

func TestActorGeneration(t *testing.T) {
	actor := &ActorDecl{
		Access: AccessPublic,
		Name:   &Identifier{Name: "ModelContainer"},
		Members: []Decl{
			&VarDecl{
				Tok:  "let",
				Name: &Identifier{Name: "model"},
				Type: &Identifier{Name: "Model"},
			},
			&VarDecl{
				Tok:  "let",
				Name: &Identifier{Name: "tokenizer"},
				Type: &Identifier{Name: "Tokenizer"},
			},
		},
	}

	code := GenerateActor(actor)

	// Check for struct declaration
	if !strings.Contains(code, "type ModelContainer struct") {
		t.Errorf("expected 'type ModelContainer struct' in output:\n%s", code)
	}

	// Check for mutex field
	if !strings.Contains(code, "mu sync.Mutex") {
		t.Errorf("expected 'mu sync.Mutex' in output:\n%s", code)
	}

	// Check for Perform method
	if !strings.Contains(code, "func (c *ModelContainer) Perform") {
		t.Errorf("expected Perform method in output:\n%s", code)
	}

	// Check for Model field
	if !strings.Contains(code, "Model Model") {
		t.Errorf("expected 'Model Model' field in output:\n%s", code)
	}

	t.Log("Generated code:\n", code)
}
