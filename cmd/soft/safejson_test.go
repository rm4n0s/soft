package main

import (
	"encoding/json"
	"testing"
)

func TestSafeJSON(t *testing.T) {
	for _, tc := range []struct{ name, value, want string }{
		{"plain text stays", "viewer", `["viewer"]`},
		{"a bidirectional override", "Evil\u202ename", `["Evil\u202ename"]`},
		{"DEL and a C1 control", "a\x7fb\u0085", `["a\u007fb\u0085"]`},
		{"a zero-width space", "a\u200bb", `["a\u200bb"]`},
		{"a format character beyond U+FFFF", "a\U000E0041", `["a\udb40\udc41"]`},
		{"an escape, escaped by encoding/json already", "a\x1b[31m", `["a\u001b[31m"]`},
		{"other letters stay", "Εφαρμογή", `["Εφαρμογή"]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal([]string{tc.value})
			if err != nil {
				t.Fatal(err)
			}
			got := safeJSON(data)
			if string(got) != tc.want {
				t.Errorf("safeJSON(%s) = %s, want %s", data, got, tc.want)
			}
			var back []string
			if err := json.Unmarshal(got, &back); err != nil || len(back) != 1 || back[0] != tc.value {
				t.Errorf("read back as %q, %v; want %q", back, err, tc.value)
			}
		})
	}
	indented, err := json.MarshalIndent([]string{"a", "b"}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if got := safeJSON(indented); string(got) != string(indented) {
		t.Errorf("the indentation changed: %q", got)
	}
}
