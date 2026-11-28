package ios

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/rm4n0s/errors"
)

// The Tags of the property-list reader.
const (
	TagPlistTooLarge         = "IOSPlistTooLarge"
	TagPlistSyntax           = "IOSPlistSyntax"
	TagPlistNotPlist         = "IOSPlistNotPlist"
	TagPlistTrailing         = "IOSPlistTrailing"
	TagPlistTooDeep          = "IOSPlistTooDeep"
	TagPlistTooMany          = "IOSPlistTooMany"
	TagPlistElement          = "IOSPlistElement"
	TagPlistKeyMissing       = "IOSPlistKeyMissing"
	TagPlistValueMissing     = "IOSPlistValueMissing"
	TagPlistTextStray        = "IOSPlistTextStray"
	TagPlistValueInvalid     = "IOSPlistValueInvalid"
	TagPlistBoolNotEmpty     = "IOSPlistBoolNotEmpty"
	TagPlistTextNotSimple    = "IOSPlistTextNotSimple"
	TagPlistSyntaxText       = "IOSPlistSyntaxText"
	TagPlistDictValueMissing = "IOSPlistDictValueMissing"
	TagPlistTextBetween      = "IOSPlistTextBetween"
	TagPlistSyntaxToken      = "IOSPlistSyntaxToken"
	TagPlistTrailingElement  = "IOSPlistTrailingElement"
)

// Limits of a property list (docs/SPEC.md §7.7).
const (
	// MaxPlistBytes bounds a property list.
	MaxPlistBytes = 256 << 10
	// MaxPlistValues bounds the values of a property list, keys not counted.
	MaxPlistValues = 10000
	// MaxPlistDepth bounds how deep dicts and arrays nest.
	MaxPlistDepth = 16
)

// plistReader reads a property list of XML: dict, array, string, integer, real, true, false,
// date and data. A dict is a map[string]any, an array a []any, an integer an int64, a real a
// float64, a date a time.Time and data a []byte.
type plistReader struct {
	d      *xml.Decoder
	values int
}

// ReadPlist reads a property list of XML within the limits (docs/SPEC.md §7.7).
func ReadPlist(data []byte) (any, error) {
	if len(data) > MaxPlistBytes {
		return nil, errors.New(TagPlistTooLarge, "the property list is larger than Soft reads", "bytes", len(data), "limit", MaxPlistBytes)
	}
	r := &plistReader{d: xml.NewDecoder(bytes.NewReader(data))}
	r.d.Strict = true
	start, err := r.next()
	if err != nil {
		return nil, err
	}
	if start == nil || start.Name.Local != "plist" {
		return nil, errors.New(TagPlistNotPlist, "the document is not a property list")
	}
	first, err := r.next()
	if err != nil {
		return nil, err
	}
	if first == nil {
		return nil, errors.New(TagPlistValueMissing, "the property list holds no value")
	}
	v, err := r.value(*first, 1)
	if err != nil {
		return nil, err
	}
	// After the value: </plist>, then nothing but space, comments and processing instructions.
	if end, err := r.next(); err != nil || end != nil {
		if err != nil {
			return nil, err
		}
		return nil, errors.New(TagPlistTrailing, "the property list holds more than one value", "element", end.Name.Local)
	}
	for {
		tok, err := r.d.Token()
		if err == io.EOF {
			return v, nil
		}
		if err != nil {
			return nil, errors.NewErr(TagPlistSyntax, err)
		}
		switch tok := tok.(type) {
		case xml.CharData:
			if len(bytes.TrimSpace(tok)) > 0 {
				return nil, errors.New(TagPlistTextStray, "text after the property list")
			}
		case xml.StartElement:
			return nil, errors.New(TagPlistTrailingElement, "an element after the property list", "element", tok.Name.Local)
		}
	}
}

// next returns the next start element, skipping space, comments, processing instructions and
// directives; nil when an end element comes first.
func (r *plistReader) next() (*xml.StartElement, error) {
	for {
		tok, err := r.d.Token()
		if err != nil {
			return nil, errors.NewErr(TagPlistSyntaxToken, err)
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			return &tok, nil
		case xml.EndElement:
			return nil, nil
		case xml.CharData:
			if len(bytes.TrimSpace(tok)) > 0 {
				return nil, errors.New(TagPlistTextBetween, "text between the elements of a property list", "text", strings.TrimSpace(string(tok[:min(len(tok), 40)])))
			}
		}
	}
}

// value reads the value that start opens, at depth.
func (r *plistReader) value(start xml.StartElement, depth int) (any, error) {
	r.values++
	if r.values > MaxPlistValues {
		return nil, errors.New(TagPlistTooMany, "the property list has more values than Soft reads", "limit", MaxPlistValues)
	}
	switch start.Name.Local {
	case "dict", "array":
		if depth > MaxPlistDepth {
			return nil, errors.New(TagPlistTooDeep, "the property list nests deeper than Soft reads", "limit", MaxPlistDepth)
		}
		return r.container(start.Name.Local == "dict", depth)
	case "true", "false":
		if end, err := r.next(); err != nil || end != nil {
			if err != nil {
				return nil, err
			}
			return nil, errors.New(TagPlistBoolNotEmpty, "a true or false holds an element", "element", end.Name.Local)
		}
		return start.Name.Local == "true", nil
	case "string", "integer", "real", "date", "data":
		s, err := r.text()
		if err != nil {
			return nil, err
		}
		return r.scalar(start.Name.Local, s)
	}
	return nil, errors.New(TagPlistElement, "an element a property list does not have", "element", start.Name.Local)
}

// container reads a dict or an array to its end.
func (r *plistReader) container(dict bool, depth int) (any, error) {
	m := map[string]any{}
	var list []any
	for {
		start, err := r.next()
		if err != nil {
			return nil, err
		}
		if start == nil {
			if dict {
				return m, nil
			}
			return list, nil
		}
		if !dict {
			v, err := r.value(*start, depth+1)
			if err != nil {
				return nil, err
			}
			list = append(list, v)
			continue
		}
		if start.Name.Local != "key" {
			return nil, errors.New(TagPlistKeyMissing, "a value of a dict has no key", "element", start.Name.Local)
		}
		key, err := r.text()
		if err != nil {
			return nil, err
		}
		vstart, err := r.next()
		if err != nil {
			return nil, err
		}
		if vstart == nil {
			return nil, errors.New(TagPlistDictValueMissing, "a key of a dict has no value", "key", key)
		}
		v, err := r.value(*vstart, depth+1)
		if err != nil {
			return nil, err
		}
		m[key] = v
	}
}

// text reads the text of an element to its end; an element inside it is an error.
func (r *plistReader) text() (string, error) {
	var b strings.Builder
	for {
		tok, err := r.d.Token()
		if err != nil {
			return "", errors.NewErr(TagPlistSyntaxText, err)
		}
		switch tok := tok.(type) {
		case xml.CharData:
			b.Write(tok)
		case xml.EndElement:
			return b.String(), nil
		case xml.StartElement:
			return "", errors.New(TagPlistTextNotSimple, "an element inside a text of a property list", "element", tok.Name.Local)
		}
	}
}

// scalar turns the text of a simple element into its value.
func (r *plistReader) scalar(kind, s string) (any, error) {
	var v any
	var err error
	switch kind {
	case "string":
		return s, nil
	case "integer":
		v, err = strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	case "real":
		v, err = strconv.ParseFloat(strings.TrimSpace(s), 64)
	case "date":
		v, err = time.Parse(time.RFC3339, strings.TrimSpace(s))
	case "data":
		v, err = base64.StdEncoding.DecodeString(strings.Join(strings.Fields(s), ""))
	}
	if err != nil {
		return nil, errors.NewErr(TagPlistValueInvalid, err).SetMetadata("kind", kind)
	}
	return v, nil
}
