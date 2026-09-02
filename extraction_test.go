package swiftgo

import (
    "testing"
)

func TestClassExtraction(t *testing.T) {
    body := `class M: Module {
    var x = Linear(10, 10)
}
let m = M()
XCTAssertNotNil(m)`

    translator := NewTranslator()
    result := translator.TranslateBodyWithExtraction(body, "TestFoo")
    
    t.Logf("Extracted Classes: %d", len(result.ExtractedClasses))
    for i, ec := range result.ExtractedClasses {
        t.Logf("Class %d: Name=%s, Prefix=%s", i, ec.Name, ec.Prefix)
    }
    
    t.Logf("Body:\n%s", result.Body)
    
    t.Logf("Generated Classes:\n%s", GeneratePackageLevelClasses(result.ExtractedClasses))
    
    if len(result.ExtractedClasses) == 0 {
        t.Errorf("Expected at least one extracted class, got 0")
    }
}
