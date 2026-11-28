package desktop

import (
	"strings"
	"testing"
)

func TestAutostartGolden(t *testing.T) {
	for name, data := range map[string][]byte{
		"Golden-autostart.desktop":        RenderAutostart("/home/someone/go/bin/gsoft", "io.github.rm4n0s.soft"),
		"Golden-autostart-quoted.desktop": RenderAutostart("/home/some one/bin/gsoft", ""),
	} {
		golden(t, name, data)
		validate(t, data, "soft-gsoft")
	}
}

// autostartRuns says whether an autostart entry starts program in the background, without the
// icon that was not given.
func autostartRuns(data []byte, program string) bool {
	return strings.Contains(string(data), "Exec="+program+" --background\n") && !strings.Contains(string(data), "Icon=")
}
