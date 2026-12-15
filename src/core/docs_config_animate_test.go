package qrtx

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// docs-animate-config S7: the list is read in order, and a bad value is an
// error naming the key while the rest of .sdd.yaml still loads.
func TestDocsAnimateSetting(t *testing.T) {
	root := t.TempDir()
	read := func(yaml string) (DocsAnimation, error) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, RepoConfigFile), []byte(yaml), 0o644); err != nil {
			t.Fatal(err)
		}
		return AnimateSettings(root)
	}
	a, err := read("docs:\n  animate: [webp, local, gif, wiki]\n")
	if want := (DocsAnimation{Local: true, Wiki: true, Formats: []string{AnimWebP, AnimGIF}}); err != nil || !reflect.DeepEqual(a, want) {
		t.Errorf("list: %+v %v", a, err)
	}
	for _, yaml := range []string{"docs: {}\n", "docs:\n  animate: []\n", "docs:\n  animate:\n"} {
		if a, err := read(yaml); err != nil || len(a.Options(0)) != 0 {
			t.Errorf("%q: %+v %v", yaml, a, err)
		}
	}
	for _, yaml := range []string{
		"docs:\n  animate: gif\n",
		"docs:\n  animate: true\n",
		"docs:\n  animate: [gif, mp4]\n",
		"docs:\n  animate: [[gif]]\n",
		"docs:\n  animate: {gif: true}\n",
	} {
		_, err := read(yaml)
		if err == nil || !strings.Contains(err.Error(), "docs.animate") {
			t.Errorf("%q: %v", yaml, err)
		}
		if _, err := LoadRepoConfig(root); err != nil {
			t.Errorf("%q breaks .sdd.yaml for every command: %v", yaml, err)
		}
	}
}
