package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/tmc/swiftgo/swiftgen"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: swiftgo <command> [args]")
		os.Exit(1)
	}

	cmd := os.Args[1]
	switch cmd {
	case "inspect":
		if len(os.Args) < 3 {
			fmt.Println("Usage: swiftgo inspect <Framework>")
			os.Exit(1)
		}
		fw := os.Args[2]
		fmt.Printf("Inspecting %s...\n", fw)
		
	case "gen":
		if len(os.Args) < 5 || os.Args[3] != "-o" {
			fmt.Println("Usage: swiftgo gen <Framework> -o <outdir>")
			os.Exit(1)
		}
		fw := os.Args[2]
		outdir := os.Args[4]
		fmt.Printf("Generating %s to %s...\n", fw, outdir)
		gen := swiftgen.Generator{Module: fw}
		out, err := gen.Generate()
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		os.MkdirAll(outdir, 0755)
		for k, v := range out {
			os.WriteFile(filepath.Join(outdir, k), v, 0644)
		}

	case "verify":
		if len(os.Args) < 3 {
			fmt.Println("Usage: swiftgo verify <dir>")
			os.Exit(1)
		}
		dir := os.Args[2]
		fmt.Printf("Verifying %s...\n", dir)
		
	default:
		fmt.Printf("Unknown command: %s\n", cmd)
		os.Exit(1)
	}
}
