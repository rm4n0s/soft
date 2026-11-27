// Command makelogo writes Soft's logo into a module's packaging folder: logo.svg and
// icons/soft-<size>.png for each of icon.Sizes (go generate in internal/gui/icon).
//
// Usage: makelogo <packaging folder>
package main

import (
	"bytes"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strconv"

	"github.com/rm4n0s/soft/internal/gui/icon"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: makelogo <packaging folder>")
		os.Exit(2)
	}
	if err := write(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "makelogo:", err)
		os.Exit(1)
	}
}

// write writes the files into dir.
func write(dir string) error {
	if err := os.MkdirAll(filepath.Join(dir, "icons"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "logo.svg"), []byte(icon.SVG()), 0o644); err != nil {
		return err
	}
	for _, size := range icon.Sizes {
		var b bytes.Buffer
		if err := png.Encode(&b, icon.Draw(size)); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "icons", "soft-"+strconv.Itoa(size)+".png"), b.Bytes(), 0o644); err != nil {
			return err
		}
	}
	return nil
}
