package swiftgo_test

import (
	"fmt"
	"testing"

	"github.com/tmc/swiftgo"
)

func TestFuncType(t *testing.T) {
	tr := swiftgo.NewTranslator()
	
	// Test 1: Simple function type in variable declaration
	swift := `let fn: ([MLXArray]) -> [MLXArray] = { x in [x[0].square()] }`
	go_code := tr.TranslateBody(swift)
	fmt.Println("=== Test 1: Function type variable ===")
	fmt.Println("Swift:", swift)
	fmt.Println("Go:", go_code)
	
	// Test 2: Function declaration with array params/return
	swift2 := `func process(_ x: [MLXArray]) -> [MLXArray] { return [x[0]] }`
	go_code2 := tr.TranslateBody(swift2)
	fmt.Println("\n=== Test 2: Function declaration ===")
	fmt.Println("Swift:", swift2)
	fmt.Println("Go:", go_code2)
}
