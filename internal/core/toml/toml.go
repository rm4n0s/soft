// Package toml reads the part of TOML that a manifest needs (docs/SPEC.md §8.2): comments, bare
// and quoted keys, tables and arrays of tables, basic and literal strings, integers, booleans and
// arrays. Anything else of TOML is refused with an error that names the line, never read wrongly.
package toml

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/rm4n0s/errors"
)

// The Tags of this package's errors. Every one has the metadata "line", the line of the input
// (from 1) where the problem is.
const (
	TagInvalidUTF8                = "TomlInvalidUTF8"
	TagControlCharacter           = "TomlControlCharacter"
	TagKeyInvalid                 = "TomlKeyInvalid"
	TagKeyMultilineString         = "TomlKeyMultilineString"
	TagSpecialFloatUnsupported    = "TomlSpecialFloatUnsupported"
	TagKeyStringUnterminated      = "TomlKeyStringUnterminated"
	TagDottedKeyUnsupported       = "TomlDottedKeyUnsupported"
	TagEqualsExpected             = "TomlEqualsExpected"
	TagKeyDuplicate               = "TomlKeyDuplicate"
	TagTrailingText               = "TomlTrailingText"
	TagTableNameUnterminated      = "TomlTableNameUnterminated"
	TagDottedTableUnsupported     = "TomlDottedTableUnsupported"
	TagTableDuplicate             = "TomlTableDuplicate"
	TagTableConflict              = "TomlTableConflict"
	TagArrayOfTablesConflict      = "TomlArrayOfTablesConflict"
	TagValueExpected              = "TomlValueExpected"
	TagValueInvalid               = "TomlValueInvalid"
	TagMultilineStringUnsupported = "TomlMultilineStringUnsupported"
	TagInlineTableUnsupported     = "TomlInlineTableUnsupported"
	TagNumberUnsupported          = "TomlNumberUnsupported"
	TagIntegerInvalid             = "TomlIntegerInvalid"
	TagStringUnterminated         = "TomlStringUnterminated"
	TagEscapeInvalid              = "TomlEscapeInvalid"
	TagLiteralUnterminated        = "TomlLiteralUnterminated"
	TagArrayUnterminated          = "TomlArrayUnterminated"
	TagArrayCommaExpected         = "TomlArrayCommaExpected"
	TagArrayTooDeep               = "TomlArrayTooDeep"
)

// maxDepth bounds how deep arrays may be inside arrays.
const maxDepth = 16

// Table is a TOML table. A value is a string, an int64, a bool, a []any of values, a Table, or
// a []Table (an array of tables).
type Table map[string]any

// parser reads one input.
type parser struct {
	s string
	p int
}

// line is the line of the position p, from 1.
func (ps *parser) line() int {
	return 1 + strings.Count(ps.s[:ps.p], "\n")
}

// eof says whether the input is read.
func (ps *parser) eof() bool { return ps.p >= len(ps.s) }

// peek returns the byte at the position, or 0 at the end.
func (ps *parser) peek() byte {
	if ps.eof() {
		return 0
	}
	return ps.s[ps.p]
}

// skipSpace skips spaces and tabs.
func (ps *parser) skipSpace() {
	for !ps.eof() && (ps.s[ps.p] == ' ' || ps.s[ps.p] == '\t') {
		ps.p++
	}
}

// skipComment skips a comment to the end of its line, when one starts here.
func (ps *parser) skipComment() {
	if ps.peek() == '#' {
		for !ps.eof() && ps.s[ps.p] != '\n' {
			ps.p++
		}
	}
}

// skipBlank skips spaces, tabs, comments and newlines.
func (ps *parser) skipBlank() {
	for {
		ps.skipSpace()
		ps.skipComment()
		if ps.peek() != '\n' {
			return
		}
		ps.p++
	}
}

// Parse reads a TOML document.
func Parse(data []byte) (Table, error) {
	s := string(data)
	s = strings.TrimPrefix(s, "\uFEFF")
	if !utf8.ValidString(s) {
		bad := 0
		for i, r := range s {
			if r == utf8.RuneError {
				if _, size := utf8.DecodeRuneInString(s[i:]); size == 1 {
					bad = i
					break
				}
			}
		}
		return nil, errors.New(TagInvalidUTF8, "the file is not valid UTF-8", "line", 1+strings.Count(s[:bad], "\n"))
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		crlf := c == '\r' && i+1 < len(s) && s[i+1] == '\n'
		if (c < 0x20 && c != '\t' && c != '\n' && !crlf) || c == 0x7f {
			return nil, errors.New(TagControlCharacter, "the file holds a control character", "line", 1+strings.Count(s[:i], "\n"))
		}
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	ps := &parser{s: s}
	root := Table{}
	cur := root
	defined := map[string]bool{}
	for {
		ps.skipBlank()
		if ps.eof() {
			return root, nil
		}
		if ps.peek() == '[' {
			t, err := ps.header(root, defined)
			if err != nil {
				return nil, err
			}
			cur = t
			continue
		}
		line := ps.line()
		key, err := ps.key()
		if err != nil {
			return nil, err
		}
		ps.skipSpace()
		if ps.peek() == '.' {
			return nil, errors.New(TagDottedKeyUnsupported, "dotted keys are not supported", "line", line, "key", key)
		}
		if ps.peek() != '=' {
			return nil, errors.New(TagEqualsExpected, "a key must be followed by =", "line", line, "key", key)
		}
		ps.p++
		ps.skipSpace()
		value, err := ps.value(0)
		if err != nil {
			return nil, err
		}
		if _, dup := cur[key]; dup {
			return nil, errors.New(TagKeyDuplicate, "the key is given twice", "line", line, "key", key)
		}
		cur[key] = value
		if err := ps.endOfLine(); err != nil {
			return nil, err
		}
	}
}

// endOfLine reads what may end a line: spaces, a comment, the newline or the end.
func (ps *parser) endOfLine() error {
	ps.skipSpace()
	ps.skipComment()
	if ps.eof() || ps.peek() == '\n' {
		return nil
	}
	return errors.New(TagTrailingText, "unexpected text after the value", "line", ps.line())
}

// header reads a [table] or [[array of tables]] line and returns the table that the next keys go
// into.
func (ps *parser) header(root Table, defined map[string]bool) (Table, error) {
	line := ps.line()
	array := strings.HasPrefix(ps.s[ps.p:], "[[")
	if array {
		ps.p += 2
	} else {
		ps.p++
	}
	ps.skipSpace()
	name, err := ps.key()
	if err != nil {
		return nil, err
	}
	ps.skipSpace()
	if ps.peek() == '.' {
		return nil, errors.New(TagDottedTableUnsupported, "dotted table names are not supported", "line", line, "table", name)
	}
	closing := "]"
	if array {
		closing = "]]"
	}
	if !strings.HasPrefix(ps.s[ps.p:], closing) {
		return nil, errors.New(TagTableNameUnterminated, "the table name must end with "+closing, "line", line, "table", name)
	}
	ps.p += len(closing)
	if err := ps.endOfLine(); err != nil {
		return nil, err
	}
	t := Table{}
	existing, exists := root[name]
	if array {
		switch list := existing.(type) {
		case nil:
			root[name] = []Table{t}
		case []Table:
			root[name] = append(list, t)
		default:
			return nil, errors.New(TagArrayOfTablesConflict, "the name of the array of tables is already used", "line", line, "table", name)
		}
		return t, nil
	}
	if exists {
		if _, isTable := existing.(Table); isTable && defined[name] {
			return nil, errors.New(TagTableDuplicate, "the table is given twice", "line", line, "table", name)
		}
		return nil, errors.New(TagTableConflict, "the name of the table is already used", "line", line, "table", name)
	}
	root[name] = t
	defined[name] = true
	return t, nil
}

// key reads a bare or quoted key.
func (ps *parser) key() (string, error) {
	line := ps.line()
	switch ps.peek() {
	case '"':
		if strings.HasPrefix(ps.s[ps.p:], `"""`) {
			return "", errors.New(TagKeyMultilineString, "a key cannot be a multi-line string", "line", line)
		}
		return ps.basicString()
	case '\'':
		end := strings.IndexAny(ps.s[ps.p+1:], "'\n")
		if end < 0 || ps.s[ps.p+1+end] != '\'' {
			return "", errors.New(TagKeyStringUnterminated, "the quoted key has no closing quote", "line", line)
		}
		key := ps.s[ps.p+1 : ps.p+1+end]
		ps.p += end + 2
		return key, nil
	}
	start := ps.p
	for !ps.eof() && bareKeyByte(ps.s[ps.p]) {
		ps.p++
	}
	if ps.p == start {
		return "", errors.New(TagKeyInvalid, "a key was expected", "line", line)
	}
	return ps.s[start:ps.p], nil
}

// bareKeyByte says whether c may be in a bare key.
func bareKeyByte(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-'
}

// value reads a value at the given depth of arrays.
func (ps *parser) value(depth int) (any, error) {
	line := ps.line()
	rest := ps.s[ps.p:]
	switch c := ps.peek(); {
	case ps.eof() || c == '\n' || c == '#':
		return nil, errors.New(TagValueExpected, "a value was expected", "line", line)
	case strings.HasPrefix(rest, `"""`) || strings.HasPrefix(rest, "'''"):
		return nil, errors.New(TagMultilineStringUnsupported, "multi-line strings are not supported", "line", line)
	case c == '"':
		return ps.basicString()
	case c == '\'':
		return ps.literalString()
	case c == '[':
		return ps.array(depth + 1)
	case c == '{':
		return nil, errors.New(TagInlineTableUnsupported, "inline tables are not supported", "line", line)
	case c == '+' || c == '-' || (c >= '0' && c <= '9'):
		return ps.number()
	}
	word := ps.token()
	switch word {
	case "true":
		return true, nil
	case "false":
		return false, nil
	case "inf", "nan":
		return nil, errors.New(TagSpecialFloatUnsupported, "only integers are supported", "line", line, "value", word)
	}
	return nil, errors.New(TagValueInvalid, "the value is not a string, an integer, a boolean or an array", "line", line, "value", word)
}

// token reads up to the next space, comma, closing bracket, comment or newline.
func (ps *parser) token() string {
	start := ps.p
	for !ps.eof() && !strings.ContainsRune(" \t\n,]#", rune(ps.s[ps.p])) {
		ps.p++
	}
	return ps.s[start:ps.p]
}

// number reads an integer; other numbers and dates are refused.
func (ps *parser) number() (any, error) {
	line := ps.line()
	word := ps.token()
	digits := strings.TrimLeft(word, "+-")
	if strings.ContainsAny(digits, ".eE:T+-") || strings.HasPrefix(digits, "0x") || strings.HasPrefix(digits, "0o") ||
		strings.HasPrefix(digits, "0b") || digits == "inf" || digits == "nan" {
		return nil, errors.New(TagNumberUnsupported, "only integers are supported", "line", line, "value", word)
	}
	valid := len(word)-len(digits) <= 1 && digits != "" && (digits == "0" || digits[0] != '0') &&
		!strings.HasPrefix(digits, "_") && !strings.HasSuffix(digits, "_") && !strings.Contains(digits, "__")
	n, err := strconv.ParseInt(strings.ReplaceAll(word, "_", ""), 10, 64)
	if !valid || err != nil {
		return nil, errors.New(TagIntegerInvalid, "the integer is not valid", "line", line, "value", word)
	}
	return n, nil
}

// basicString reads a "..." string with its escapes.
func (ps *parser) basicString() (string, error) {
	line := ps.line()
	ps.p++ // the opening quote
	var b strings.Builder
	for {
		if ps.eof() || ps.peek() == '\n' {
			return "", errors.New(TagStringUnterminated, "the string has no closing quote", "line", line)
		}
		c := ps.s[ps.p]
		ps.p++
		switch c {
		case '"':
			return b.String(), nil
		case '\\':
			r, ok := ps.escape()
			if !ok {
				return "", errors.New(TagEscapeInvalid, "the string has an escape that is not valid", "line", line)
			}
			b.WriteRune(r)
		default:
			b.WriteByte(c)
		}
	}
}

// escape reads what follows a backslash and returns the character it stands for.
func (ps *parser) escape() (rune, bool) {
	if ps.eof() {
		return 0, false
	}
	c := ps.s[ps.p]
	ps.p++
	switch c {
	case 'b':
		return '\b', true
	case 't':
		return '\t', true
	case 'n':
		return '\n', true
	case 'f':
		return '\f', true
	case 'r':
		return '\r', true
	case '"':
		return '"', true
	case '\\':
		return '\\', true
	case 'u', 'U':
		n := 4
		if c == 'U' {
			n = 8
		}
		if ps.p+n > len(ps.s) {
			return 0, false
		}
		hex := ps.s[ps.p : ps.p+n]
		v, err := strconv.ParseUint(hex, 16, 32)
		if err != nil || strings.ContainsAny(hex, "+-") {
			return 0, false
		}
		r := rune(v)
		if !utf8.ValidRune(r) {
			return 0, false
		}
		ps.p += n
		return r, true
	}
	return 0, false
}

// literalString reads a '...' string, which has no escapes.
func (ps *parser) literalString() (string, error) {
	line := ps.line()
	end := strings.IndexAny(ps.s[ps.p+1:], "'\n")
	if end < 0 || ps.s[ps.p+1+end] != '\'' {
		return "", errors.New(TagLiteralUnterminated, "the string has no closing quote", "line", line)
	}
	s := ps.s[ps.p+1 : ps.p+1+end]
	ps.p += end + 2
	return s, nil
}

// array reads a [...] array, which may span lines and end with a comma.
func (ps *parser) array(depth int) ([]any, error) {
	line := ps.line()
	if depth > maxDepth {
		return nil, errors.New(TagArrayTooDeep, "the arrays are nested too deep", "line", line)
	}
	ps.p++ // [
	list := []any{}
	for {
		ps.skipBlank()
		if ps.eof() {
			return nil, errors.New(TagArrayUnterminated, "the array has no closing ]", "line", line)
		}
		if ps.peek() == ']' {
			ps.p++
			return list, nil
		}
		v, err := ps.value(depth)
		if err != nil {
			return nil, err
		}
		list = append(list, v)
		ps.skipBlank()
		switch ps.peek() {
		case ',':
			ps.p++
		case ']':
			ps.p++
			return list, nil
		default:
			if ps.eof() {
				continue // the top of the loop says that the array has no end
			}
			return nil, errors.New(TagArrayCommaExpected, "the values of an array are separated by commas", "line", ps.line())
		}
	}
}
