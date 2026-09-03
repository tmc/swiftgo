//go:build ignore

package ast

import "fmt"

func DebugTupleParsing() {
    code := `x.shape.0`
    lexer := NewLexer(code)
    
    // Print tokens
    for {
        tok := lexer.NextToken()
        fmt.Printf("Token: %v %q\n", tok.Type, tok.Literal)
        if tok.Type == EOF {
            break
        }
    }
}
