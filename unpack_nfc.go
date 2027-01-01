package fyaml

import (
	"strings"
	"unicode"
)

// nfdName returns a canonical decomposition used only to detect NFC/NFD
// sibling collisions. golang.org/x/text is not a dependency, so this is a
// small check: Latin-1 and Latin Extended-A precomposed letters, Hangul
// syllables, and combining-mark attachment. It is not a full Unicode NFC.
func nfdName(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if d, ok := latinDecomp[r]; ok {
			b.WriteString(d)
			continue
		}
		if d, ok := hangulDecomp(r); ok {
			b.WriteString(d)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func nameFold(s string) string {
	return strings.ToLower(nfdName(s))
}

func hangulDecomp(r rune) (string, bool) {
	const (
		sBase  = 0xAC00
		lBase  = 0x1100
		vBase  = 0x1161
		tBase  = 0x11A7
		lCount = 19
		vCount = 21
		tCount = 28
		nCount = vCount * tCount
		sCount = lCount * nCount
	)
	sIndex := int(r) - sBase
	if sIndex < 0 || sIndex >= sCount {
		return "", false
	}
	l := lBase + sIndex/nCount
	v := vBase + (sIndex%nCount)/tCount
	t := sIndex % tCount
	out := []rune{rune(l), rune(v)}
	if t != 0 {
		out = append(out, rune(tBase+t))
	}
	return string(out), true
}

// latinDecomp covers precomposed Latin letters whose NFD form is a base
// letter plus combining marks. Generated from the Unicode Latin-1 and
// Latin Extended-A canonical decompositions.
var latinDecomp = map[rune]string{
	0x00C0: "A\u0300", 0x00C1: "A\u0301", 0x00C2: "A\u0302", 0x00C3: "A\u0303",
	0x00C4: "A\u0308", 0x00C5: "A\u030A", 0x00C7: "C\u0327", 0x00C8: "E\u0300",
	0x00C9: "E\u0301", 0x00CA: "E\u0302", 0x00CB: "E\u0308", 0x00CC: "I\u0300",
	0x00CD: "I\u0301", 0x00CE: "I\u0302", 0x00CF: "I\u0308", 0x00D1: "N\u0303",
	0x00D2: "O\u0300", 0x00D3: "O\u0301", 0x00D4: "O\u0302", 0x00D5: "O\u0303",
	0x00D6: "O\u0308", 0x00D9: "U\u0300", 0x00DA: "U\u0301", 0x00DB: "U\u0302",
	0x00DC: "U\u0308", 0x00DD: "Y\u0301", 0x00E0: "a\u0300", 0x00E1: "a\u0301",
	0x00E2: "a\u0302", 0x00E3: "a\u0303", 0x00E4: "a\u0308", 0x00E5: "a\u030A",
	0x00E7: "c\u0327", 0x00E8: "e\u0300", 0x00E9: "e\u0301", 0x00EA: "e\u0302",
	0x00EB: "e\u0308", 0x00EC: "i\u0300", 0x00ED: "i\u0301", 0x00EE: "i\u0302",
	0x00EF: "i\u0308", 0x00F1: "n\u0303", 0x00F2: "o\u0300", 0x00F3: "o\u0301",
	0x00F4: "o\u0302", 0x00F5: "o\u0303", 0x00F6: "o\u0308", 0x00F9: "u\u0300",
	0x00FA: "u\u0301", 0x00FB: "u\u0302", 0x00FC: "u\u0308", 0x00FD: "y\u0301",
	0x00FF: "y\u0308",
	0x0100: "A\u0304", 0x0101: "a\u0304", 0x0102: "A\u0306", 0x0103: "a\u0306",
	0x0104: "A\u0328", 0x0105: "a\u0328", 0x0106: "C\u0301", 0x0107: "c\u0301",
	0x0108: "C\u0302", 0x0109: "c\u0302", 0x010A: "C\u0307", 0x010B: "c\u0307",
	0x010C: "C\u030C", 0x010D: "c\u030C", 0x010E: "D\u030C", 0x010F: "d\u030C",
	0x0112: "E\u0304", 0x0113: "e\u0304", 0x0114: "E\u0306", 0x0115: "e\u0306",
	0x0116: "E\u0307", 0x0117: "e\u0307", 0x0118: "E\u0328", 0x0119: "e\u0328",
	0x011A: "E\u030C", 0x011B: "e\u030C", 0x011C: "G\u0302", 0x011D: "g\u0302",
	0x011E: "G\u0306", 0x011F: "g\u0306", 0x0120: "G\u0307", 0x0121: "g\u0307",
	0x0122: "G\u0327", 0x0123: "g\u0327", 0x0124: "H\u0302", 0x0125: "h\u0302",
	0x0128: "I\u0303", 0x0129: "i\u0303", 0x012A: "I\u0304", 0x012B: "i\u0304",
	0x012C: "I\u0306", 0x012D: "i\u0306", 0x012E: "I\u0328", 0x012F: "i\u0328",
	0x0130: "I\u0307", 0x0134: "J\u0302", 0x0135: "j\u0302", 0x0136: "K\u0327",
	0x0137: "k\u0327", 0x0139: "L\u0301", 0x013A: "l\u0301", 0x013B: "L\u0327",
	0x013C: "l\u0327", 0x013D: "L\u030C", 0x013E: "l\u030C", 0x0143: "N\u0301",
	0x0144: "n\u0301", 0x0145: "N\u0327", 0x0146: "n\u0327", 0x0147: "N\u030C",
	0x0148: "n\u030C", 0x014C: "O\u0304", 0x014D: "o\u0304", 0x014E: "O\u0306",
	0x014F: "o\u0306", 0x0150: "O\u030B", 0x0151: "o\u030B", 0x0154: "R\u0301",
	0x0155: "r\u0301", 0x0156: "R\u0327", 0x0157: "r\u0327", 0x0158: "R\u030C",
	0x0159: "r\u030C", 0x015A: "S\u0301", 0x015B: "s\u0301", 0x015C: "S\u0302",
	0x015D: "s\u0302", 0x015E: "S\u0327", 0x015F: "s\u0327", 0x0160: "S\u030C",
	0x0161: "s\u030C", 0x0162: "T\u0327", 0x0163: "t\u0327", 0x0164: "T\u030C",
	0x0165: "t\u030C", 0x0168: "U\u0303", 0x0169: "u\u0303", 0x016A: "U\u0304",
	0x016B: "u\u0304", 0x016C: "U\u0306", 0x016D: "u\u0306", 0x016E: "U\u030A",
	0x016F: "u\u030A", 0x0170: "U\u030B", 0x0171: "u\u030B", 0x0172: "U\u0328",
	0x0173: "u\u0328", 0x0174: "W\u0302", 0x0175: "w\u0302", 0x0176: "Y\u0302",
	0x0177: "y\u0302", 0x0178: "Y\u0308", 0x0179: "Z\u0301", 0x017A: "z\u0301",
	0x017B: "Z\u0307", 0x017C: "z\u0307", 0x017D: "Z\u030C", 0x017E: "z\u030C",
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
	if len(name) > 255 {
		return UnpackReasonUnsafeName, "unsafe file name"
	}
	if name == "." || name == ".." || strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, 0) {
		return UnpackReasonUnsafeName, "unsafe file name"
	}
	if strings.HasPrefix(name, "@") || strings.HasPrefix(name, ".") {
		return UnpackReasonUnsafeName, "unsafe file name"
	}
	if strings.HasSuffix(name, " ") || strings.HasSuffix(name, ".") {
		return UnpackReasonUnsafeName, "unsafe file name"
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
