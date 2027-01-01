package fyaml

import (
	"runtime"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/jksmth/fyaml/v2/internal/filetree"
)

func nfcName(s string) string {
	return norm.NFC.String(s)
}

func nameFold(s string) string {
	return strings.ToLower(nfcName(s))
}

func windowsReservedName(name string) bool {
	base := name
	if i := strings.IndexByte(name, '.'); i >= 0 {
		base = name[:i]
	}
	base = strings.ToUpper(strings.TrimRight(base, " "))
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) {
		return base[3] >= '1' && base[3] <= '9'
	}
	return false
}

func unsafeNameReason(name string) (UnpackReason, string) {
	if name == "" {
		return UnpackReasonUnsafeName, "empty key"
	}
	// Pack skips dotfiles and treats @ names as parent files or folders.
	if filetree.IsDotName(name) || strings.HasPrefix(name, "@") {
		return UnpackReasonUnsafeName, "unsafe file name"
	}
	// Write-safety rules: a key becomes a file or folder name on disk.
	if len(name) > 255 {
		return UnpackReasonUnsafeName, "unsafe file name"
	}
	if name == "." || name == ".." || strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, 0) {
		return UnpackReasonUnsafeName, "unsafe file name"
	}
	if strings.HasSuffix(name, " ") || strings.HasSuffix(name, ".") {
		return UnpackReasonUnsafeName, "unsafe file name"
	}
	// Windows rejects these characters, or reads : as part of another file. They
	// work elsewhere and keys such as build:linux are common, so only Windows
	// keeps them in the parent file.
	if runtime.GOOS == "windows" && strings.ContainsAny(name, `<>:"|?*`) {
		return UnpackReasonUnsafeName, "unsafe file name on Windows"
	}
	if windowsReservedName(name) {
		return UnpackReasonUnsafeName, "unsafe file name"
	}
	for _, r := range name {
		if r == 0 || unicode.IsControl(r) {
			return UnpackReasonUnsafeName, "unsafe file name"
		}
	}
	return "", ""
}
