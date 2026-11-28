package app

import "strings"

// autostartStarts says whether the autostart entry starts program in the background.
func autostartStarts(data []byte, program string) bool {
	return strings.Contains(string(data), "Exec="+program+" --background\n")
}

// autostartIcon says whether the autostart entry has the icon, or none when icon is "".
func autostartIcon(data []byte, icon string) bool {
	if icon == "" {
		return !strings.Contains(string(data), "Icon=")
	}
	return strings.Contains(string(data), "Icon="+icon+"\n")
}
