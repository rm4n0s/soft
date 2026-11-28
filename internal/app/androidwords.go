package app

import (
	"strconv"
	"strings"

	"github.com/rm4n0s/soft/internal/core/android"
)

// onPhone says on which phone: " on Pixel 9", or nothing for a phone without a model.
func onPhone(model string) string {
	if model == "" {
		return ""
	}
	return " on " + safeValue(model)
}

// AndroidInstallWords says what an install did on a phone: "installed notes v1.4.2 on Pixel 9",
// "updated notes v1.4.1 -> v1.4.2 on Pixel 9", "notes was not installed".
func AndroidInstallWords(r AndroidResult) string {
	switch {
	case !r.Updated:
		return safeValue(r.Name) + " was not installed" + onPhone(r.Phone)
	case r.Before == "":
		return "installed " + safeValue(r.Name) + " " + safeValue(r.After) + onPhone(r.Phone)
	case r.Before == r.After:
		return "installed " + safeValue(r.Name) + " " + safeValue(r.After) + " again" + onPhone(r.Phone)
	}
	return "updated " + safeValue(r.Name) + " " + safeValue(r.Before) + " -> " + safeValue(r.After) + onPhone(r.Phone)
}

// AndroidUpdateWords says what an update did to one app of a phone, as UpdateWords does.
func AndroidUpdateWords(r AndroidResult) string {
	switch {
	case r.Updated && r.State == Missing:
		return "installed " + safeValue(r.Name) + " " + safeValue(r.After) + " again" + onPhone(r.Phone)
	case r.Updated:
		return "updated " + safeValue(r.Name) + " " + safeValue(r.Before) + " -> " + safeValue(r.After) + onPhone(r.Phone)
	case r.Err != nil || r.State == CheckFailed:
		return safeValue(r.Name) + " was not updated"
	}
	return safeValue(r.Name) + " " + safeValue(r.After) + " is " + StateWords(r.State)
}

// AndroidAppState is the state the UIs show for an app of a phone's list without asking the Go
// command: from the phone and what the last check recorded.
func AndroidAppState(a AndroidApp) State {
	switch {
	case a.Missing:
		return Missing
	case a.AvailableVersion != "" && a.AvailableVersion != a.Version:
		return Outdated
	}
	return ""
}

// AndroidStateWords says the state of an app of a phone's list: "update available (v1.5.0)",
// "missing", or nothing.
func AndroidStateWords(a AndroidApp) string {
	switch AndroidAppState(a) {
	case Missing:
		return "missing"
	case Outdated:
		return "update available (" + safeValue(a.AvailableVersion) + ")"
	}
	return ""
}

// PhoneStateWords says the state of a phone: "ready", "not allowed yet: accept the prompt on the
// phone", "offline".
func PhoneStateWords(p android.Phone) string {
	switch p.State {
	case android.StateDevice:
		if !p.Supported() {
			return "32-bit: not supported"
		}
		return "ready"
	case android.StateUnauthorized:
		return "not allowed yet: accept the prompt on the phone"
	}
	return "offline"
}

// PhoneWords names a phone in one line: "Pixel 9 (PIXEL1), Android 15".
func PhoneWords(p android.Phone) string {
	name := safeValue(p.Serial)
	if p.Model != "" {
		name = safeValue(p.Model) + " (" + name + ")"
	}
	if p.Release != "" {
		name += ", Android " + safeValue(p.Release)
	}
	return name
}

// AndroidVersionWords says a phone's Android: "15 (API 35)", or nothing when it is not known.
func AndroidVersionWords(p android.Phone) string {
	switch {
	case p.Release == "":
		return ""
	case p.API == 0:
		return safeValue(p.Release)
	}
	return safeValue(p.Release) + " (API " + strconv.Itoa(p.API) + ")"
}

// NoPhonesWords is what the programs say when adb sees no phone.
const NoPhonesWords = "No phone is connected. Connect one by USB and turn on USB debugging in its developer options."

// NoAndroidAppsWords is what the programs say of an empty list of a phone.
const NoAndroidAppsWords = "Soft installed no app on this phone."

// SigningKeyWords says whether the Android signing key is stored.
func SigningKeyWords(stored bool) string {
	if stored {
		return "An Android signing key is stored in the keyring. Back it up with: soft android key export <file>."
	}
	return "No Android signing key is stored yet: Soft makes one at the first install on a phone."
}

// ReplaceKeyWords is the question before a stored signing key is replaced (docs/SPEC.md §21.3).
const ReplaceKeyWords = "Replace the stored Android signing key? The apps signed with it can then only be removed from the phones and installed again, which loses their data."

// permissionsWords lists permissions in one line, made safe.
func permissionsWords(permissions []string) string {
	safe := make([]string, len(permissions))
	for i, p := range permissions {
		safe[i] = safeValue(p)
	}
	return strings.Join(safe, ", ")
}
