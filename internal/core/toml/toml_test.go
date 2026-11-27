package toml

import (
	"reflect"
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/core/errtest"
)

// esc turns "%u" and "%U" into the TOML escapes \u and \U, so that the inputs below hold the
// escapes and not the characters.
func esc(s string) string {
	return strings.NewReplacer("%u", `\`+"u", "%U", `\`+"U").Replace(s)
}

func TestParseAManifest(t *testing.T) {
	input := `# The applications of the module.
[[app]]
cmd        = "./cmd/app"   # the package
name       = "App"
categories = ["Network", "Utility",]
keywords   = [
  "ssh",     # one
  'server',  # two
]
terminal   = false
"quoted key" = 'C:\no\escapes'
count = -42

[[app]]
cmd = "./cmd/other"
name = "Other"
terminal = true

[meta]
nested = [[1, 2], [], ["a"]]
big = 1_000
plus = +7
zero = 0
`
	got, err := Parse([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	want := Table{
		"app": []Table{
			{
				"cmd": "./cmd/app", "name": "App", "categories": []any{"Network", "Utility"},
				"keywords": []any{"ssh", "server"}, "terminal": false, "quoted key": `C:\no\escapes`, "count": int64(-42),
			},
			{"cmd": "./cmd/other", "name": "Other", "terminal": true},
		},
		"meta": Table{
			"nested": []any{[]any{int64(1), int64(2)}, []any{}, []any{"a"}},
			"big":    int64(1000), "plus": int64(7), "zero": int64(0),
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Parse() =\n%#v\nwant\n%#v", got, want)
	}
}

func TestParseValues(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  any
	}{
		{"an empty string", `v = ""`, ""},
		{"each escape", esc(`v = "b\b t\t n\n f\f r\r q\" s\\ e%u00e9 g%U0001F600"`), "b\b t\t n\n f\f r\r q\" s\\ e\u00e9 g\U0001F600"},
		{"a literal string keeps backslashes", `v = 'a\nb'`, `a\nb`},
		{"a string with a #", `v = "a # b" # c`, "a # b"},
		{"text of other scripts", `v = "Εφαρμογή 応用"`, "Εφαρμογή 応用"},
		{"the largest integer", `v = 9223372036854775807`, int64(9223372036854775807)},
		{"the smallest integer", `v = -9223372036854775808`, int64(-9223372036854775808)},
		{"an array of booleans", `v = [true,false]`, []any{true, false}},
		{"an empty array over lines", "v = [\n\n]", []any{}},
		{"a tab before the value", "v =\t\"x\"", "x"},
		{"Windows line endings", "v = [\r\n 1,\r\n]\r\n", []any{int64(1)}},
		{"a byte order mark", "\uFEFFv = 1", int64(1)},
		{"a key that is a number", `1 = 1`, int64(1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse([]byte(tt.input))
			if err != nil {
				t.Fatal(err)
			}
			for _, v := range got {
				if !reflect.DeepEqual(v, tt.want) {
					t.Errorf("value = %#v, want %#v", v, tt.want)
				}
			}
			if len(got) != 1 {
				t.Errorf("Parse() = %v", got)
			}
		})
	}
	t.Run("nothing", func(t *testing.T) {
		for _, input := range []string{"", "\n\n", "# only a comment", "  \t\n# a\n\n"} {
			got, err := Parse([]byte(input))
			if err != nil || len(got) != 0 {
				t.Errorf("Parse(%q) = %v, %v", input, got, err)
			}
		}
	})
}

func TestParseRefuses(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantTag  string
		wantLine int
	}{
		{"invalid UTF-8", "a = 1\nb = \"\xff\"", "Parse.TomlInvalidUTF8", 2},
		{"a control character", "a = 1\nb = \"\x1b[31m\"", "Parse.TomlControlCharacter", 2},
		{"a control character in a comment", "# \x07\n", "Parse.TomlControlCharacter", 1},
		{"a lone carriage return", "a = 1\rb = 2", "Parse.TomlControlCharacter", 1},
		{"DEL", "a = '\x7f'", "Parse.TomlControlCharacter", 1},
		{"no key", "= 1", "parser.key.TomlKeyInvalid", 1},
		{"a key with a bad character", "a/b = 1", "Parse.TomlEqualsExpected", 1},
		{"a multi-line string as a key", `"""a""" = 1`, "parser.key.TomlKeyMultilineString", 1},
		{"a quoted key without its end", "'a = 1", "parser.key.TomlKeyStringUnterminated", 1},
		{"a dotted key", "a.b = 1", "Parse.TomlDottedKeyUnsupported", 1},
		{"no =", "a 1", "Parse.TomlEqualsExpected", 1},
		{"a key given twice", "a = 1\n\na = 2", "Parse.TomlKeyDuplicate", 3},
		{"a key given twice in an array of tables", "[[x]]\na = 1\na = 2", "Parse.TomlKeyDuplicate", 3},
		{"text after the value", "a = 1 2", "parser.endOfLine.TomlTrailingText", 1},
		{"text after a string", `a = "x"y`, "parser.endOfLine.TomlTrailingText", 1},
		{"text after a table name", "[a] b = 1", "parser.endOfLine.TomlTrailingText", 1},
		{"a table name without its end", "[a\nb = 1", "parser.header.TomlTableNameUnterminated", 1},
		{"an array of tables with one bracket", "[[a]\n", "parser.header.TomlTableNameUnterminated", 1},
		{"a dotted table name", "[a.b]", "parser.header.TomlDottedTableUnsupported", 1},
		{"a table given twice", "[a]\nx = 1\n[a]", "parser.header.TomlTableDuplicate", 3},
		{"a table named like a key", "a = 1\n[a]", "parser.header.TomlTableConflict", 2},
		{"a table named like an array of tables", "[[a]]\n[a]", "parser.header.TomlTableConflict", 2},
		{"an array of tables named like a table", "[a]\n[[a]]", "parser.header.TomlArrayOfTablesConflict", 2},
		{"an array of tables named like a key", "a = 1\n[[a]]", "parser.header.TomlArrayOfTablesConflict", 2},
		{"no value", "a =", "parser.value.TomlValueExpected", 1},
		{"no value before a comment", "a = # x", "parser.value.TomlValueExpected", 1},
		{"a bare word", "a = yes", "parser.value.TomlValueInvalid", 1},
		{"True in capitals", "a = True", "parser.value.TomlValueInvalid", 1},
		{"a multi-line basic string", "a = \"\"\"x\"\"\"", "parser.value.TomlMultilineStringUnsupported", 1},
		{"a multi-line literal string", "a = '''x'''", "parser.value.TomlMultilineStringUnsupported", 1},
		{"an inline table", "a = { b = 1 }", "parser.value.TomlInlineTableUnsupported", 1},
		{"a float", "a = 1.5", "parser.number.TomlNumberUnsupported", 1},
		{"an exponent", "a = 1e5", "parser.number.TomlNumberUnsupported", 1},
		{"a date", "a = 1979-05-27", "parser.number.TomlNumberUnsupported", 1},
		{"a time", "a = 07:32:00", "parser.number.TomlNumberUnsupported", 1},
		{"a hexadecimal integer", "a = 0xff", "parser.number.TomlNumberUnsupported", 1},
		{"infinity", "a = inf", "parser.value.TomlSpecialFloatUnsupported", 1},
		{"not a number", "a = nan", "parser.value.TomlSpecialFloatUnsupported", 1},
		{"signed infinity", "a = -inf", "parser.number.TomlNumberUnsupported", 1},
		{"a leading zero", "a = 012", "parser.number.TomlIntegerInvalid", 1},
		{"a lone sign", "a = -", "parser.number.TomlIntegerInvalid", 1},
		{"two signs", "a = --1", "parser.number.TomlIntegerInvalid", 1},
		{"a trailing underscore", "a = 1_", "parser.number.TomlIntegerInvalid", 1},
		{"two underscores", "a = 1__0", "parser.number.TomlIntegerInvalid", 1},
		{"too large", "a = 9223372036854775808", "parser.number.TomlIntegerInvalid", 1},
		{"a string without its end", "a = \"x\nb = 1", "parser.basicString.TomlStringUnterminated", 1},
		{"a string at the end of the file", `a = "x`, "parser.basicString.TomlStringUnterminated", 1},
		{"an unknown escape", `a = "\q"`, "parser.basicString.TomlEscapeInvalid", 1},
		{"a short unicode escape", esc(`a = "%u12"`), "parser.basicString.TomlEscapeInvalid", 1},
		{"a surrogate", esc(`a = "%uD800"`), "parser.basicString.TomlEscapeInvalid", 1},
		{"beyond Unicode", esc(`a = "%U00110000"`), "parser.basicString.TomlEscapeInvalid", 1},
		{"a backslash at the end", `a = "\`, "parser.basicString.TomlEscapeInvalid", 1},
		{"a literal string without its end", "a = 'x\nb = 1", "parser.literalString.TomlLiteralUnterminated", 1},
		{"an array without its end", "a = [1,\n2", "parser.array.TomlArrayUnterminated", 1},
		{"an array without its end after a comma", "a = [1,", "parser.array.TomlArrayUnterminated", 1},
		{"an array without commas", "a = [1\n 2]", "parser.array.TomlArrayCommaExpected", 2},
		{"two commas", "a = [1,,2]", "parser.value.TomlValueInvalid", 1},
		{"arrays nested too deep", "a = " + strings.Repeat("[", 20) + strings.Repeat("]", 20), "parser.array.TomlArrayTooDeep", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.input))
			meta := errtest.Route(t, err, tt.wantTag)
			if meta["line"] != tt.wantLine {
				t.Errorf("line = %v, want %d", meta["line"], tt.wantLine)
			}
		})
	}
}
