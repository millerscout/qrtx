package kit

import (
	"errors"
	"os"
	"path/filepath"
)

// WriteSecretFile replaces path with data, mode 0600, in a directory it creates
// 0700. The data goes to a uniquely named temporary file in the same directory
// (so a stale file or a second writer never shares a name), which is renamed
// over path; the temporary file is removed on any failure. An existing target
// with a wider mode ends 0600.
func WriteSecretFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	name := f.Name()
	_, werr := f.Write(data)
	cerr := f.Chmod(0o600)
	if err := errors.Join(werr, cerr, f.Close()); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}
