package ios_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/ios"
)

func TestReadPlist(t *testing.T) {
	doc := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<!-- a comment -->
<plist version="1.0">
<dict>
	<key>Name</key><string>Notes &amp; more</string>
	<key>Count</key><integer> -42 </integer>
	<key>Ratio</key><real>1.5</real>
	<key>On</key><true/>
	<key>Off</key><false/>
	<key>When</key><date>2026-12-05T20:30:32Z</date>
	<key>Data</key><data>
	AAEC
	AwQ=
	</data>
	<key>List</key><array><string>a</string><dict/><array/></array>
	<key>Empty</key><string></string>
</dict>
</plist>
<!-- after -->
`
	v, err := ios.ReadPlist([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"Name": "Notes & more", "Count": int64(-42), "Ratio": 1.5, "On": true, "Off": false,
		"When": time.Date(2026, 12, 5, 20, 30, 32, 0, time.UTC), "Data": []byte{0, 1, 2, 3, 4},
		"List": []any{"a", map[string]any{}, []any(nil)}, "Empty": "",
	}
	if !reflect.DeepEqual(v, want) {
		t.Errorf("ReadPlist() = %#v\nwant %#v", v, want)
	}
}

func TestReadPlistRefuses(t *testing.T) {
	nested := func(n int) string {
		return "<plist>" + strings.Repeat("<array>", n) + strings.Repeat("</array>", n) + "</plist>"
	}
	tests := []struct {
		name  string
		doc   string
		route string
	}{
		{"too large", "<plist><string>" + strings.Repeat("x", ios.MaxPlistBytes) + "</string></plist>", "ReadPlist.IOSPlistTooLarge"},
		{"empty", "", "plistReader.next.IOSPlistSyntaxToken"},
		{"not a property list", "<dict/>", "ReadPlist.IOSPlistNotPlist"},
		{"no value", "<plist></plist>", "ReadPlist.IOSPlistValueMissing"},
		{"two values", "<plist><string>a</string><string>b</string></plist>", "ReadPlist.IOSPlistTrailing"},
		{"an element after it", "<plist><string>a</string></plist><plist/>", "ReadPlist.IOSPlistTrailingElement"},
		{"text after it", "<plist><string>a</string></plist>junk", "ReadPlist.IOSPlistTextStray"},
		{"broken after it", "<plist><string>a</string></plist><!-- ", "ReadPlist.IOSPlistSyntax"},
		{"too deep", nested(ios.MaxPlistDepth + 1), "plistReader.value.IOSPlistTooDeep"},
		{"too many", "<plist><array>" + strings.Repeat("<true/>", ios.MaxPlistValues) + "</array></plist>", "plistReader.value.IOSPlistTooMany"},
		{"an unknown element", "<plist><script/></plist>", "plistReader.value.IOSPlistElement"},
		{"a value without a key", "<plist><dict><string>a</string></dict></plist>", "plistReader.container.IOSPlistKeyMissing"},
		{"a key without a value", "<plist><dict><key>a</key></dict></plist>", "plistReader.container.IOSPlistDictValueMissing"},
		{"text between elements", "<plist><dict>junk<key>a</key><true/></dict></plist>", "plistReader.next.IOSPlistTextBetween"},
		{"a true with an element", "<plist><true><x/></true></plist>", "plistReader.value.IOSPlistBoolNotEmpty"},
		{"a string with an element", "<plist><string>a<b/></string></plist>", "plistReader.text.IOSPlistTextNotSimple"},
		{"a string not ended", "<plist><string>a", "plistReader.text.IOSPlistSyntaxText"},
		{"an entity of its own", `<!DOCTYPE plist [<!ENTITY a "aaaaaaaaaa">]><plist><string>&a;&a;</string></plist>`, "plistReader.text.IOSPlistSyntaxText"},
		{"an integer that is not one", "<plist><integer>4x</integer></plist>", "plistReader.scalar.IOSPlistValueInvalid"},
		{"a real that is not one", "<plist><real>one</real></plist>", "plistReader.scalar.IOSPlistValueInvalid"},
		{"a date that is not one", "<plist><date>yesterday</date></plist>", "plistReader.scalar.IOSPlistValueInvalid"},
		{"data that is not base64", "<plist><data>!!</data></plist>", "plistReader.scalar.IOSPlistValueInvalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ios.ReadPlist([]byte(tt.doc))
			errtest.Route(t, err, tt.route)
		})
	}
	if _, err := ios.ReadPlist([]byte(nested(ios.MaxPlistDepth))); err != nil {
		t.Errorf("a property list as deep as the limit: %v", err)
	}
}
