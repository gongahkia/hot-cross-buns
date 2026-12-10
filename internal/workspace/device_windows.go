package workspace

import "strings"

// reservedDeviceName reports a path element that names a DOS device, such as
// NUL, CON or COM1, with or without an extension. Recent Windows releases and
// Go versions treat "NUL.txt" as an ordinary name, but older Windows opens the
// device, so these names are refused on Windows.
func reservedDeviceName(path string) bool {
	elements := strings.FieldsFunc(path, func(r rune) bool { return r == '\\' || r == '/' })
	for _, element := range elements {
		base := strings.TrimRight(element, " .")
		if dot := strings.IndexByte(base, '.'); dot >= 0 {
			base = base[:dot]
		}
		base = strings.ToUpper(strings.TrimRight(base, " "))
		switch base {
		case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
			return true
		}
		if strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT") {
			switch base[3:] {
			case "1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³":
				return true
			}
		}
	}
	return false
}
