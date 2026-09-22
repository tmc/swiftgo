package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	root := flag.String("root", ".", "repository root")
	dry := flag.Bool("n", false, "report what would change; write nothing")
	flag.Parse()

	edges, err := collect(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "specfollow:", err)
		os.Exit(1)
	}
	if len(edges) == 0 {
		fmt.Fprintln(os.Stderr, "specfollow: no declarations found at all; the walk is broken "+
			"or the marker spelling changed, so writing nothing would be a false clean")
		os.Exit(1)
	}

	byParent := map[string][]Edge{}
	for _, e := range edges {
		if _, err := os.Stat(filepath.Join(*root, e.Parent)); err != nil {
			fmt.Fprintf(os.Stderr, "specfollow: %s declares follows-up-on %s, which does not exist\n",
				e.Child, e.Parent)
			os.Exit(1)
		}
		byParent[e.Parent] = append(byParent[e.Parent], e)
	}

	changed := 0
	for parent, es := range byParent {
		path := filepath.Join(*root, parent)
		b, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintln(os.Stderr, "specfollow:", err)
			os.Exit(1)
		}
		next, err := Replace(string(b), Render(es))
		if err != nil {
			fmt.Fprintf(os.Stderr, "specfollow: %s: %v\n", parent, err)
			os.Exit(1)
		}
		if next == string(b) {
			continue
		}
		changed++
		fmt.Printf("specfollow: %s <- %d declaration(s)\n", parent, len(es))
		if *dry {
			continue
		}
		if err := os.WriteFile(path, []byte(next), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "specfollow:", err)
			os.Exit(1)
		}
	}
	verb := "changed"
	if *dry {
		verb = "would change"
	}
	fmt.Printf("specfollow: %d declaration(s) across %d parent(s); %d file(s) %s\n",
		len(edges), len(byParent), changed, verb)
}

// collect parses every spec under root and returns the declared edges.
func collect(root string) ([]Edge, error) {
	specs, err := filepath.Glob(filepath.Join(root, "docs/specs/*.md"))
	if err != nil {
		return nil, err
	}
	var edges []Edge
	for _, s := range specs {
		b, err := os.ReadFile(s)
		if err != nil {
			return nil, err
		}
		name, err := filepath.Rel(root, s)
		if err != nil {
			return nil, err
		}
		name = filepath.ToSlash(name)
		es, err := ParseDeclarations(string(b), name)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", name, err)
		}
		edges = append(edges, es...)
	}
	return edges, nil
}
