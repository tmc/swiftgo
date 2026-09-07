package main

import "fmt"

func ExampleClassify() {
	m, ok := Classify("unavailable: introduced in macOS 26.5; the target is macOS 26.0")
	fmt.Println(m.Name, m.Class, ok)
	_, ok = Classify("a new refusal without a rule")
	fmt.Println(ok)
	// Output:
	// deployment-target ADDRESSABLE true
	// false
}

func ExamplePartitionRefusals() {
	p := PartitionRefusals(map[string]int{"unavailable: introduced in macOS 26.5; the target is macOS 26.0": 2})
	fmt.Println(p.Total, p.ByClass[Addressable], p.UnclassifiedRow)
	// Output: 2 2 0
}

func ExamplePartition_Report() {
	p := PartitionRefusals(map[string]int{"unavailable: introduced in macOS 26.5; the target is macOS 26.0": 2})
	fmt.Print(p.Report())
	// Output:
	//   IMPOSSIBLE          0
	//   OUT-OF-SCOPE        0
	//   ADDRESSABLE         2
	//   classified          2
	//
	//   by mechanism:
	//          2  deployment-target        ADDRESSABLE
}
