package main

import (
	"os"
	"path/filepath"
	"testing"
)

func sampleAssembly(t *testing.T, files map[string][]byte) string {
	t.Helper()
	path := filepath.Join(os.Getenv("SystemRoot"), "System32", "kernel32.dll")
	dll, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	v, err := epVersion(path)
	if err != nil {
		t.Fatal(err)
	}
	files[epDLL] = dll
	return v
}
