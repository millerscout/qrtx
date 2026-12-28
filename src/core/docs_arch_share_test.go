package qrtx

import (
	"reflect"
	"testing"
)

// The scan an architecture view leaves for the rest of a docs run is the one
// ScanGoPackages would have made.
func TestScanGoPackagesSharedByArchView(t *testing.T) {
	root := t.TempDir()
	writeT(t, root, "go.mod", "module example.com/m\n\ngo 1.24\n")
	writeT(t, root, "a/a.go", "package a\n\nimport \"example.com/m/b\"\n\nfunc A() { b.B() }\n")
	writeT(t, root, "b/b.go", "package b\n\nfunc B() {}\n")

	want, err := ScanGoPackages(root)
	if err != nil {
		t.Fatal(err)
	}
	defer shareGoScan()()
	if _, err := BuildArchView(root); err != nil {
		t.Fatal(err)
	}
	got, ok := sharedGoScan.get(root)
	if !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("shared scan (%v) is %+v, want %+v", ok, got, want)
	}
}
