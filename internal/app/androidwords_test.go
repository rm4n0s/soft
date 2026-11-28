package app

import (
	"testing"

	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/store"
)

func TestAndroidWords(t *testing.T) {
	evil := "\x1b[2J"
	for _, tt := range []struct{ got, want string }{
		{AndroidInstallWords(AndroidResult{Name: "notes", After: "v1.0.0", Updated: true, Phone: "Pixel 9"}), "installed notes v1.0.0 on Pixel 9"},
		{AndroidInstallWords(AndroidResult{Name: "notes", Before: "v1.0.0", After: "v1.1.0", Updated: true, Phone: "Pixel 9"}), "updated notes v1.0.0 -> v1.1.0 on Pixel 9"},
		{AndroidInstallWords(AndroidResult{Name: "notes", Before: "v1.0.0", After: "v1.0.0", Updated: true}), "installed notes v1.0.0 again"},
		{AndroidInstallWords(AndroidResult{Name: "notes" + evil, Phone: "Pixel" + evil}), "notes\ufffd[2J was not installed on Pixel\ufffd[2J"},
		{AndroidUpdateWords(AndroidResult{Name: "notes", Before: "v1", After: "v2", Updated: true, State: Outdated, Phone: "P"}), "updated notes v1 -> v2 on P"},
		{AndroidUpdateWords(AndroidResult{Name: "notes", After: "v2", Updated: true, State: Missing}), "installed notes v2 again"},
		{AndroidUpdateWords(AndroidResult{Name: "notes", State: CheckFailed}), "notes was not updated"},
		{AndroidUpdateWords(AndroidResult{Name: "notes", After: "v2", State: UpToDate}), "notes v2 is up to date"},
		{AndroidStateWords(AndroidApp{AndroidApp: store.AndroidApp{Version: "v1", AvailableVersion: "v2" + evil}}), "update available (v2\ufffd[2J)"},
		{AndroidStateWords(AndroidApp{AndroidApp: store.AndroidApp{Version: "v1", AvailableVersion: "v2"}, Missing: true}), "missing"},
		{AndroidStateWords(AndroidApp{AndroidApp: store.AndroidApp{Version: "v1"}}), ""},
		{PhoneStateWords(android.Phone{State: android.StateDevice, ABIs: []string{android.ABIArm64}}), "ready"},
		{PhoneStateWords(android.Phone{State: android.StateDevice, ABIs: []string{"armeabi"}}), "32-bit: not supported"},
		{PhoneStateWords(android.Phone{State: android.StateUnauthorized}), "not allowed yet: accept the prompt on the phone"},
		{PhoneStateWords(android.Phone{State: android.StateOffline}), "offline"},
		{PhoneWords(android.Phone{Serial: "PIXEL1", Model: "Pixel 9", Release: "15"}), "Pixel 9 (PIXEL1), Android 15"},
		{PhoneWords(android.Phone{Serial: "R58M"}), "R58M"},
		{AndroidVersionWords(android.Phone{Release: "15", API: 35}), "15 (API 35)"},
		{AndroidVersionWords(android.Phone{Release: "15"}), "15"},
		{AndroidVersionWords(android.Phone{}), ""},
		{SigningKeyWords(true), "An Android signing key is stored in the keyring. Back it up with: soft android key export <file>."},
		{SigningKeyWords(false), "No Android signing key is stored yet: Soft makes one at the first install on a phone."},
		{AndroidQuestionWords(AndroidQuestion{App: "N" + evil, Version: "v1", Tool: "gomobile", ToolModule: "golang.org/x/mobile", ToolVersion: "v0.1.0", Phone: "P", Serial: "S"}),
			"Soft will build N\ufffd[2J v1 for Android with gomobile v0.1.0 (run with go run, from golang.org/x/mobile at that version), sign it with your Android key and install it on P (S). It asks for no permission."},
	} {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}
