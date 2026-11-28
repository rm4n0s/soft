package app

import "strings"

// autostartStarts says whether the launch agent starts program in the background.
func autostartStarts(data []byte, program string) bool {
	return strings.Contains(string(data), "<string>"+program+"</string>\n\t\t<string>--background</string>")
}

// autostartIcon is true: a launch agent has no icon.
func autostartIcon([]byte, string) bool { return true }
