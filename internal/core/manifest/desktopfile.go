package manifest

import (
	"strings"
	"unicode/utf8"

	"github.com/rm4n0s/errors"
)

// The Tags of the errors of the Desktop Entry reader. Every one has the metadata "line".
const (
	TagDesktopInvalidUTF8   = "DesktopFileInvalidUTF8"
	TagDesktopGroupInvalid  = "DesktopFileGroupInvalid"
	TagDesktopGroupTwice    = "DesktopFileGroupTwice"
	TagDesktopKeyOutside    = "DesktopFileKeyOutsideGroup"
	TagDesktopLineInvalid   = "DesktopFileLineInvalid"
	TagDesktopKeyInvalid    = "DesktopFileKeyInvalid"
	TagDesktopKeyDuplicate  = "DesktopFileKeyDuplicate"
	TagDesktopControlInLine = "DesktopFileControlCharacter"
)

// desktopFile is a file in the Desktop Entry format: its groups, each with its keys and raw
// values (escapes not yet read).
type desktopFile map[string]map[string]string

// parseDesktopFile reads the groups and keys of a Desktop Entry file. Keys with a locale
// ("Name[el]") are kept under their whole name.
func parseDesktopFile(data []byte) (desktopFile, error) {
	s := string(data)
	if !utf8.ValidString(s) {
		return nil, errors.New(TagDesktopInvalidUTF8, "the file is not valid UTF-8", "line", 0)
	}
	file := desktopFile{}
	var group map[string]string
	for i, raw := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		n := i + 1
		for _, r := range raw {
			if (r < 0x20 && r != '\t') || r == 0x7f {
				return nil, errors.New(TagDesktopControlInLine, "the file holds a control character", "line", n)
			}
		}
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			name, ok := strings.CutSuffix(line[1:], "]")
			if !ok || name == "" || strings.ContainsAny(name, "[]") {
				return nil, errors.New(TagDesktopGroupInvalid, "the group header is not valid", "line", n)
			}
			if _, dup := file[name]; dup {
				return nil, errors.New(TagDesktopGroupTwice, "the group is given twice", "line", n, "group", name)
			}
			group = map[string]string{}
			file[name] = group
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, errors.New(TagDesktopLineInvalid, "a line must be a group, a comment or key=value", "line", n)
		}
		if group == nil {
			return nil, errors.New(TagDesktopKeyOutside, "a key comes before the first group", "line", n)
		}
		key = strings.TrimSpace(key)
		if !validDesktopKey(key) {
			return nil, errors.New(TagDesktopKeyInvalid, "the key is not valid", "line", n, "key", key)
		}
		if _, dup := group[key]; dup {
			return nil, errors.New(TagDesktopKeyDuplicate, "the key is given twice", "line", n, "key", key)
		}
		group[key] = strings.TrimSpace(value)
	}
	return file, nil
}

// validDesktopKey says whether a key is letters, digits and "-", with an optional locale in
// brackets.
func validDesktopKey(key string) bool {
	name, locale, hasLocale := strings.Cut(key, "[")
	if name == "" {
		return false
	}
	for _, r := range name {
		if !bareKeyRune(r) {
			return false
		}
	}
	if hasLocale {
		inner, ok := strings.CutSuffix(locale, "]")
		return ok && inner != "" && !strings.ContainsAny(inner, "[] ")
	}
	return true
}

// bareKeyRune says whether r may be in the name of a key.
func bareKeyRune(r rune) bool {
	return r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-'
}

// desktopString reads the escapes of a string value: \s \n \t \r and \\. Another escape keeps
// its backslash.
func desktopString(v string) string {
	if !strings.Contains(v, `\`) {
		return v
	}
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		if v[i] != '\\' || i+1 == len(v) {
			b.WriteByte(v[i])
			continue
		}
		i++
		switch v[i] {
		case 's':
			b.WriteByte(' ')
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case '\\':
			b.WriteByte('\\')
		default:
			b.WriteByte('\\')
			b.WriteByte(v[i])
		}
	}
	return b.String()
}

// desktopList reads a list value: items separated by ";", with "\;" for a ";" in an item, and
// the escapes of a string. Empty items are left out.
func desktopList(v string) []string {
	var items []string
	var cur strings.Builder
	for i := 0; i < len(v); i++ {
		switch {
		case v[i] == '\\' && i+1 < len(v) && v[i+1] == ';':
			cur.WriteByte(';')
			i++
		case v[i] == '\\' && i+1 < len(v):
			cur.WriteByte(v[i])
			cur.WriteByte(v[i+1])
			i++
		case v[i] == ';':
			if s := desktopString(cur.String()); s != "" {
				items = append(items, s)
			}
			cur.Reset()
		default:
			cur.WriteByte(v[i])
		}
	}
	if s := desktopString(cur.String()); s != "" {
		items = append(items, s)
	}
	return items
}
