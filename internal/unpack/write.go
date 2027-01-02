package unpack

import (
	"fmt"
	"github.com/jksmth/fyaml/v2/internal/filetree"
	"os"
	"path/filepath"
	"sort"
)

func checkDest(dir string) error {
	// Clean drops a trailing slash, which would make Lstat follow a symlink.
	info, err := os.Lstat(filepath.Clean(dir))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("failed to stat destination %s: %w", dir, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return unpackFail(ErrDestinationSymlink, fmt.Sprintf("destination %s is a symlink", dir))
	}
	if !info.IsDir() {
		return unpackFail(ErrDestinationNotDir, fmt.Sprintf("destination %s is not a directory", dir))
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("failed to read destination %s: %w", dir, err)
	}
	if len(entries) > 0 {
		return unpackFail(ErrDestinationNotEmpty, fmt.Sprintf("destination %s is not empty: choose an empty or new folder", dir))
	}
	return nil
}

// writeTree writes the planned files into dir. Dir must be new or empty.
func WriteDest(dir string, files map[string][]byte) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("failed to create destination %s: %w", dir, err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("failed to open destination %s: %w", dir, err)
	}
	defer func() { _ = root.Close() }()
	return createTree(root, files)
}

// createTree writes files that must not exist yet. A failure removes only the
// files and folders this call created.
func createTree(root *os.Root, files map[string][]byte) error {
	var created, createdDirs []string
	err := func() error {
		for _, rel := range sortedKeys(files) {
			dest := filepath.FromSlash(rel)
			if err := mkdirTracked(root, filepath.Dir(dest), &createdDirs); err != nil {
				return err
			}
			f, err := root.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
			if err != nil {
				return fmt.Errorf("failed to write %s: %w", rel, err)
			}
			created = append(created, dest)
			if err := writeAndClose(f, rel, files[rel]); err != nil {
				return err
			}
		}
		return nil
	}()
	if err != nil {
		for _, dest := range created {
			_ = root.Remove(dest)
		}
		for i := len(createdDirs) - 1; i >= 0; i-- {
			_ = root.Remove(createdDirs[i])
		}
	}
	return err
}

func mkdirTracked(root *os.Root, dir string, created *[]string) error {
	if dir == "." || dir == "" {
		return nil
	}
	if info, err := root.Lstat(dir); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("cannot write %s: %s is a symlink", filepath.ToSlash(dir), filepath.ToSlash(dir))
		}
		if !info.IsDir() {
			return fmt.Errorf("cannot write %s: %s is not a directory", filepath.ToSlash(dir), filepath.ToSlash(dir))
		}
		return nil
	}
	parent := filepath.Dir(dir)
	if err := mkdirTracked(root, parent, created); err != nil {
		return err
	}
	if err := root.Mkdir(dir, 0o750); err != nil {
		if os.IsExist(err) {
			info, statErr := root.Lstat(dir)
			if statErr != nil {
				return fmt.Errorf("failed to create directory for %s: %w", filepath.ToSlash(dir), err)
			}
			if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				return fmt.Errorf("cannot write %s: %s is not a directory", filepath.ToSlash(dir), filepath.ToSlash(dir))
			}
			return nil
		}
		return fmt.Errorf("failed to create directory for %s: %w", filepath.ToSlash(dir), err)
	}
	*created = append(*created, dir)
	return nil
}

func writeFiles(dir string, files map[string][]byte) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("failed to open %s: %w", dir, err)
	}
	defer func() { _ = root.Close() }()
	for _, rel := range sortedKeys(files) {
		name := filepath.FromSlash(rel)
		if parent := filepath.Dir(name); parent != "." {
			if err := root.MkdirAll(parent, 0o750); err != nil {
				return fmt.Errorf("failed to create directory for %s: %w", rel, err)
			}
		}
		// #nosec G306 - 0644 is standard for config files, umask applies
		f, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return fmt.Errorf("failed to write %s: %w", rel, err)
		}
		if err := writeAndClose(f, rel, files[rel]); err != nil {
			return err
		}
	}
	return nil
}

// writeAndClose writes data and closes f. Destination policy, such as
// exclusive create and rollback, stays with the caller.
func writeAndClose(f *os.File, rel string, data []byte) error {
	_, err := f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("failed to write %s: %w", rel, err)
	}
	return nil
}

func sortedKeys(files map[string][]byte) []string {
	keys := make([]string, 0, len(files))
	for k := range files {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return filetree.PathLess(keys[i], keys[j])
	})
	return keys
}
