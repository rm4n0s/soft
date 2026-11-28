package desktop

import "strings"

// AutostartFile is the name of Soft's autostart entry on macOS: a launch agent of the user's,
// which launchd starts at login (docs/SPEC.md §10.1, D48).
const AutostartFile = "io.github.rm4n0s.soft.gsoft.plist"

// AutostartMarker is the key of the launch agent that marks it as Soft's.
const AutostartMarker = "SoftAutostart"

// autostartMarkerLine is the line that marks the launch agent as Soft's.
const autostartMarkerLine = "<key>" + AutostartMarker + "</key><string>gsoft</string>"

// RenderAutostart writes the launch agent that starts gsoft at program at login. icon is not
// used: a launch agent has none.
func RenderAutostart(program, _ string) []byte {
	var b strings.Builder
	b.WriteString(plistHeader)
	b.WriteString("<dict>\n")
	b.WriteString("\t<key>Label</key><string>io.github.rm4n0s.soft.gsoft</string>\n")
	b.WriteString("\t<key>ProgramArguments</key>\n\t<array>\n")
	b.WriteString("\t\t<string>" + xmlText(program) + "</string>\n\t\t<string>--background</string>\n\t</array>\n")
	b.WriteString("\t<key>RunAtLoad</key><true/>\n")
	b.WriteString("\t<key>ProcessType</key><string>Interactive</string>\n")
	b.WriteString("\t" + autostartMarkerLine + "\n")
	b.WriteString("</dict>\n</plist>\n")
	return []byte(b.String())
}
