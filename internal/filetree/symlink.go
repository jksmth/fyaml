package filetree

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// symlinkHopLimit is the maximum number of links followed in one chain.
// Tests lower it to cover the limit without building a long chain.
var symlinkHopLimit = 255

// readlinkFn is os.Readlink. Tests replace it to cover a failed readlink.
var readlinkFn = os.Readlink

var (
	errSymlinkCycle = errors.New("symlink cycle")
	errSymlinkHops  = errors.New("too many levels of symbolic links")
)

// skipUnpackedEntry reports whether a walked entry should be left out of the tree.
// Directory symlinks are not followed. Sockets, FIFOs, and device files are
// skipped rather than opened. Dangling and cyclic symlinks are kept so the
// read can fail with an error that names the link; buildTree still applies
// the dotfile and extension filters to the link's own name.
func skipUnpackedEntry(path string, info os.FileInfo) bool {
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Stat(path)
		if err != nil {
			// Dangling or cyclic. Name filters and the read path decide.
			return false
		}
		if target.IsDir() || !target.Mode().IsRegular() {
			return true
		}
		return false
	}
	if info.IsDir() || info.Mode().IsRegular() {
		return false
	}
	return true
}

func (n *Node) packDirectory(opts *Options) string {
	if opts != nil && opts.PackDir != "" {
		return opts.PackDir
	}
	return n.root().FullPath
}

// packRelPath is the link path relative to the pack directory, using slashes.
func (n *Node) packRelPath(opts *Options) string {
	rel, err := filepath.Rel(n.packDirectory(opts), n.FullPath)
	if err != nil || !filepath.IsLocal(rel) {
		return n.Info.Name()
	}
	return filepath.ToSlash(rel)
}

// readPackFile reads a tree file. With FollowExternalSymlinks false, the
// bytes come from os.Root opened on the pack directory. File symlinks whose
// resolved target is outside that directory fail unless the flag is set.
// Non-regular files are skipped.
func (n *Node) readPackFile(opts *Options) ([]byte, error) {
	info, err := os.Lstat(n.FullPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read file %s: %w", n.FullPath, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return n.readSymlink(opts)
	}
	if !info.Mode().IsRegular() {
		return nil, nil
	}
	if opts != nil && opts.FollowExternalSymlinks {
		data, readErr := os.ReadFile(n.FullPath)
		if readErr != nil {
			return nil, fmt.Errorf("failed to read file %s: %w", n.FullPath, readErr)
		}
		return normalizeNewlines(data), nil
	}
	rel, err := filepath.Rel(n.packDirectory(opts), n.FullPath)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, fmt.Errorf("failed to read file %s: path escapes the pack directory", n.FullPath)
	}
	return readWithinPack(n.packDirectory(opts), rel, n.FullPath)
}

func (n *Node) readSymlink(opts *Options) ([]byte, error) {
	follow := opts != nil && opts.FollowExternalSymlinks
	link := n.packRelPath(opts)

	resolved, missing, info, err := resolveSymlinkChain(n.FullPath)
	if missing != "" {
		return nil, fmt.Errorf("symlink %s is broken: target %s does not exist", link, missing)
	}
	if err != nil {
		return nil, fmt.Errorf("symlink %s is broken: %w", link, err)
	}
	// Sockets, FIFOs, devices, and directories are skipped. This includes a
	// link whose final target is outside the pack directory.
	if info == nil || !info.Mode().IsRegular() {
		return nil, nil
	}

	packRoot := n.packDirectory(opts)
	realRoot, realTarget, err := realPaths(packRoot, resolved)
	if err != nil {
		return nil, fmt.Errorf("symlink %s: %w", link, err)
	}
	rel, inside := relativeInside(realRoot, realTarget)
	if !inside && !follow {
		return nil, fmt.Errorf("symlink %s points outside the pack directory (%s); use --follow-external-symlinks to allow", link, realTarget)
	}
	if follow {
		// #nosec G304 -- opted in with FollowExternalSymlinks; target may be outside the pack directory
		data, readErr := os.ReadFile(realTarget)
		if readErr != nil {
			return nil, fmt.Errorf("failed to read file %s: %w", n.FullPath, readErr)
		}
		return normalizeNewlines(data), nil
	}

	// os.Root rejects absolute symlink targets even when they land inside the
	// root, and it stops after a short chain. The walk above decides inside
	// versus outside and names the link. Reading the resolved path through
	// os.Root still confines the open to the pack directory, including when
	// the file is replaced by an escaping symlink before the read.
	return readWithinPack(packRoot, rel, n.FullPath)
}

// resolveSymlinkChain follows path through symbolic links.
// resolved is the cleaned absolute path of the final non-symlink.
// missing is set when a link target does not exist.
// info describes that final file when resolution succeeds.
func resolveSymlinkChain(path string) (resolved, missing string, info os.FileInfo, err error) {
	cur := filepath.Clean(path)
	seen := make(map[string]struct{}, 4)
	for hop := 0; hop < symlinkHopLimit; hop++ {
		if _, ok := seen[cur]; ok {
			return "", "", nil, errSymlinkCycle
		}
		seen[cur] = struct{}{}

		st, lerr := os.Lstat(cur)
		if lerr != nil {
			if os.IsNotExist(lerr) {
				return "", cur, nil, nil
			}
			return "", "", nil, lerr
		}
		if st.Mode()&os.ModeSymlink == 0 {
			return cur, "", st, nil
		}
		target, rerr := readlinkFn(cur)
		if rerr != nil {
			return "", "", nil, rerr
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(cur), target)
		}
		cur = filepath.Clean(target)
	}
	return "", "", nil, errSymlinkHops
}

// realPaths resolves parent symlinks on the pack root and the target so a
// pack path under a symlinked directory (macOS /tmp -> /private/tmp) compares
// equal to a target that uses the other spelling.
func realPaths(packRoot, target string) (realRoot, realTarget string, err error) {
	realRoot, err = filepath.EvalSymlinks(packRoot)
	if err != nil {
		return "", "", fmt.Errorf("resolve pack directory: %w", err)
	}
	realTarget, err = filepath.EvalSymlinks(target)
	if err != nil {
		return "", "", fmt.Errorf("resolve symlink target: %w", err)
	}
	return realRoot, realTarget, nil
}

// relativeInside reports whether target is lexically inside root.
// Both paths should already be symlink-resolved.
func relativeInside(root, target string) (string, bool) {
	rel, err := filepath.Rel(root, target)
	if err != nil || !filepath.IsLocal(rel) {
		return "", false
	}
	return rel, true
}

// readWithinPack reads rel through os.Root opened on packRoot.
// rel is relative to the real pack directory and must stay inside it.
func readWithinPack(packRoot, rel, display string) ([]byte, error) {
	root, err := os.OpenRoot(packRoot)
	if err != nil {
		return nil, fmt.Errorf("failed to open pack directory %s: %w", packRoot, err)
	}
	defer func() {
		_ = root.Close()
	}()
	data, err := root.ReadFile(rel)
	if err != nil {
		return nil, fmt.Errorf("failed to read file %s: %w", display, err)
	}
	return normalizeNewlines(data), nil
}

// normalizeNewlines turns CR and CRLF into LF so a Windows YAML file parses
// the same way as the same file with Unix line endings.
func normalizeNewlines(data []byte) []byte {
	if !bytes.Contains(data, []byte{'\r'}) {
		return data
	}
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	return bytes.ReplaceAll(data, []byte{'\r'}, []byte{'\n'})
}
