package desktop

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"sort"
)

// icnsTypes are the types of the icns format that hold a PNG of each side: a side is drawn at its
// own size and, for the Retina screens, at half of it (the @2x types).
var icnsTypes = map[int][]string{
	16:   {"icp4"},
	32:   {"icp5", "ic11"},
	64:   {"icp6", "ic12"},
	128:  {"ic07"},
	256:  {"ic08", "ic13"},
	512:  {"ic09", "ic14"},
	1024: {"ic10"},
}

// ICNS makes the icon of an app bundle (an .icns file) from PNG icons: each square PNG of a side
// the format has goes in as it is, the others are left out (Soft does not scale images,
// docs/SPEC.md §9). It returns nil when no PNG fits. Data that is not a PNG is left out.
func ICNS(pngs [][]byte) []byte {
	type entry struct {
		kind string
		data []byte
	}
	var entries []entry
	seen := map[string]bool{}
	for _, data := range pngs {
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width != cfg.Height {
			continue
		}
		for _, kind := range icnsTypes[cfg.Width] {
			if !seen[kind] {
				seen[kind] = true
				entries = append(entries, entry{kind, data})
			}
		}
	}
	if len(entries) == 0 {
		return nil
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].kind < entries[j].kind })
	var body bytes.Buffer
	for _, e := range entries {
		body.WriteString(e.kind)
		_ = binary.Write(&body, binary.BigEndian, uint32(8+len(e.data))) // a bytes.Buffer does not fail
		body.Write(e.data)
	}
	var out bytes.Buffer
	out.WriteString("icns")
	_ = binary.Write(&out, binary.BigEndian, uint32(8+body.Len()))
	out.Write(body.Bytes())
	return out.Bytes()
}
