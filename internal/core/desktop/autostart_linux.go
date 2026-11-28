package desktop

import "strings"

// AutostartFile is the name of Soft's autostart entry.
const AutostartFile = "soft-gsoft.desktop"

// AutostartMarker is the key that marks the autostart entry as Soft's.
const AutostartMarker = "X-Soft-Autostart"

// autostartMarkerLine is the line that marks the autostart entry as Soft's.
const autostartMarkerLine = AutostartMarker + "=gsoft"

// RenderAutostart writes the autostart entry for gsoft at program; icon is Soft's own icon's
// name, or empty when it is not installed.
func RenderAutostart(program, icon string) []byte {
	var b strings.Builder
	b.WriteString("[Desktop Entry]\nType=Application\nName=Soft\nComment=Install and update Go applications\n")
	b.WriteString("Exec=" + execValue(program) + " --background\n")
	if icon != "" {
		b.WriteString("Icon=" + escapeString(icon) + "\n")
	}
	b.WriteString("Terminal=false\nX-GNOME-Autostart-enabled=true\n" + autostartMarkerLine + "\n")
	return []byte(b.String())
}
