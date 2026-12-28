package qrtx

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// finish-propose-single-scan S2, S3: warnings-only mode leaves the components
// out and the warnings and overlaps as they are; the full mode keeps them.
func TestProposeContextWarningsOnlyComponents(t *testing.T) {
	root := smallFixture(t)
	dir := filepath.Join(root, "sdd", "changes", "demo")
	if err := os.MkdirAll(filepath.Join(dir, "phases"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "```change\nname: demo\nstatus: planning\npackages: [util]\n```\n\n## Why\n\nx\n\n## Tasks\n\n### Phase one\n{: id=\"phase-01\" status=\"review\" file=\"phases/01.md\"}\n"
	phase := "- [ ] 1.1 Edit `svc/svc.go`.\n\n  verify: manual. covers S1\n"
	if err := os.WriteFile(filepath.Join(dir, "change.sdd.md"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "phases", "01.md"), []byte(phase), 0o644); err != nil {
		t.Fatal(err)
	}

	full, err := ProposeContext(root, "demo", ProposeContextOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if len(full.Components) != 2 {
		t.Fatalf("full run lost its components: %+v", full.Components)
	}
	warn, err := ProposeContext(root, "demo", ProposeContextOpts{WarningsOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(warn.Components) != 0 {
		t.Errorf("warnings-only run scanned the packages: %+v", warn.Components)
	}
	if !reflect.DeepEqual(warn.Warnings, full.Warnings) || !reflect.DeepEqual(warn.Overlaps, full.Overlaps) {
		t.Errorf("warnings or overlaps differ:\nwarnings %q vs %q\noverlaps %+v vs %+v", warn.Warnings, full.Warnings, warn.Overlaps, full.Overlaps)
	}
}
