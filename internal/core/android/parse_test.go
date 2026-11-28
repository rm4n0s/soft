package android

import (
	"slices"
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/core/sanitize"
)

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"35.0.0", "34.0.0", 1},
		{"34.0.0", "35.0.0", -1},
		{"35.0.0", "35.0.0", 0},
		{"35.0.1", "35.0.0", 1},
		{"36.0.0-rc1", "35.0.0", 1},
		{"36.0.0-rc1", "36.0.0", -1},
		{"36.0.0-rc2", "36.0.0-rc1", 1},
		{"27.0.12077973", "26.3.11579264", 1},
		{"100.0.0", "99.9.9", 1},
		{"x", "1.0.0", -1},
	}
	for _, tt := range tests {
		if got := compareVersions(tt.a, tt.b); got != tt.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestParseDevices(t *testing.T) {
	var many strings.Builder
	for i := range MaxPhones + 5 {
		many.WriteString("emulator-" + strings.Repeat("5", i+1) + " device\n")
	}
	tests := []struct {
		name, text string
		want       []string // serial and state
	}{
		{"the usual", "List of devices attached\n0A061JEC201633         device usb:1-4 product:panther model:Pixel_7 device:panther transport_id:2\n" +
			"emulator-5554          offline transport_id:1\nR58M123ABC   unauthorized usb:1-3 transport_id:3\n\n",
			[]string{"0A061JEC201633 device", "emulator-5554 offline", "R58M123ABC unauthorized"}},
		{"the daemon starting", "* daemon not running; starting now at tcp:5037\n* daemon started successfully\nList of devices attached\nABC device\n",
			[]string{"ABC device"}},
		{"no permissions", "List of devices attached\nABC no permissions (missing udev rules? user is in the plugdev group); see [http://developer.android.com/tools/device.html]\n",
			[]string{"ABC offline"}},
		{"recovery", "ABC recovery\n", []string{"ABC offline"}},
		{"over the network", "192.168.1.20:5555 device product:x\n", []string{"192.168.1.20:5555 device"}},
		{"hostile serials", "-s device\n--flag device\nab\x1bc device\n" + strings.Repeat("s", 101) + " device\nABC device\nABC device\n",
			[]string{"ABC device"}},
		{"too many", many.String(), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			phones := parseDevices([]byte(tt.text))
			var got []string
			for _, p := range phones {
				got = append(got, p.Serial+" "+p.State)
			}
			if tt.want == nil {
				if len(phones) != MaxPhones {
					t.Errorf("%d phones, want %d", len(phones), MaxPhones)
				}
				return
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("parseDevices = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReadProps(t *testing.T) {
	var p Phone
	readProps(&p, []byte("[ro.product.model]: [Pixel 9]\n[ro.build.version.release]: [15]\n[ro.build.version.sdk]: [35]\n"+
		"[ro.product.cpu.abilist]: [arm64-v8a,armeabi-v7a,armeabi]\n[other]: [x]\nnot a property\n"))
	if p.Model != "Pixel 9" || p.Release != "15" || p.API != 35 || !slices.Equal(p.ABIs, []string{"arm64-v8a", "armeabi-v7a", "armeabi"}) || !p.Supported() {
		t.Errorf("readProps = %+v", p)
	}
	var hostile Phone
	readProps(&hostile, []byte("[ro.product.model]: [Evil\x1b[2J\u202e\u0007"+strings.Repeat("x", 500)+"]\n"+
		"[ro.build.version.release]: [\x1b]8;;https://evil.example\x07]\n[ro.build.version.sdk]: [99999]\n"+
		"[ro.product.cpu.abilist]: [x86_64,../evil,ARM,"+strings.Repeat("a,", 20)+"x86_64]\n"))
	for _, text := range []string{hostile.Model, hostile.Release} {
		if sanitize.HasUnsafe(text) || len([]rune(text)) > maxPhoneText {
			t.Errorf("a hostile text was kept: %q", text)
		}
	}
	if hostile.API != 0 || len(hostile.ABIs) > MaxABIs || hostile.ABIs[0] != "x86_64" || slices.Contains(hostile.ABIs, "../evil") || !hostile.Supported() {
		t.Errorf("a hostile phone: API %d, ABIs %q", hostile.API, hostile.ABIs)
	}
	old := Phone{ABIs: []string{"armeabi-v7a", "armeabi"}}
	if old.Supported() {
		t.Error("a 32-bit phone is supported")
	}
}

func TestFailureReason(t *testing.T) {
	tests := []struct {
		text, code, words string
		ok                bool
	}{
		{"adb: failed to install /a.apk: Failure [INSTALL_FAILED_OLDER_SDK: Requires newer sdk version #35 (current version is #30)]",
			"INSTALL_FAILED_OLDER_SDK", "INSTALL_FAILED_OLDER_SDK: Requires newer sdk version #35 (current version is #30)", true},
		{"Failure [DELETE_FAILED_INTERNAL_ERROR]", "DELETE_FAILED_INTERNAL_ERROR", "DELETE_FAILED_INTERNAL_ERROR", true},
		{"Failure [not installed for 0]", "", "not installed for 0", true},
		{"Failure [\x1b[2Jevil\u202e: x]", "", "\ufffd[2Jevil\ufffd: x", true},
		{"Success", "", "", false},
	}
	for _, tt := range tests {
		code, words, ok := failureReason(tt.text)
		if code != tt.code || words != tt.words || ok != tt.ok {
			t.Errorf("failureReason(%q) = %q, %q, %v", tt.text, code, words, ok)
		}
	}
}

func TestRefusalWords(t *testing.T) {
	for code, want := range map[string]string{
		"INSTALL_FAILED_UPDATE_INCOMPATIBLE":  "the app on the phone was signed with another key. Remove it from the phone first, which loses its data, or import the key it was signed with",
		"INSTALL_FAILED_OLDER_SDK":            "the phone's Android is too old for the app",
		"INSTALL_FAILED_INSUFFICIENT_STORAGE": "the phone has no room left for the app",
		"INSTALL_FAILED_ABORTED":              "the phone's own words",
	} {
		if got := refusalWords(code, "the phone's own words."); got != want {
			t.Errorf("refusalWords(%s) = %q", code, got)
		}
	}
}
