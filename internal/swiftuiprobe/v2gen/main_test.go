package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestManifest(t *testing.T) {
	path := filepath.Join("..", "testdata", "v2", "operations.json")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var ops []operation
	if err := json.Unmarshal(b, &ops); err != nil {
		t.Fatal(err)
	}
	if err := validate(ops); err != nil {
		t.Fatal(err)
	}
}
