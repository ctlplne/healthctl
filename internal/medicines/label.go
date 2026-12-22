package medicines

import (
	"bytes"
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const splNamespace = "urn:hl7-org:v3"
const sectionSystem = "2.16.840.1.113883.6.1"

type LabelOrigin struct {
	SHA256  string `json:"sha256"`
	SetID   string `json:"setId"`
	Version int    `json:"version"`
}
type SectionOrigin struct {
	ID    string `json:"id"`
	Code  string `json:"code"`
	Start int    `json:"textStartByte"`
	End   int    `json:"textEndByte"`
}

type labelSection struct{ code, text string }
type sectionReader struct {
	id, code              string
	depth, textDepth      int
	seenText, unsupported bool
	content               strings.Builder
}

func attribute(t xml.StartElement, name string) string {
	result := ""
	for _, a := range t.Attr {
		if a.Name.Space == "" && a.Name.Local == name {
			if result != "" {
				return ""
			}
			result = a.Value
		}
	}
	return result
}

func supportedSection(code string) bool {
	// FDA PLR label sections for boxed warnings, contraindications and interactions.
	return code == "34066-1" || code == "34070-3" || code == "34073-7"
}

func (s *sectionReader) child(t xml.StartElement, depth int) error {
	if s.textDepth != 0 {
		// Inline emphasis preserves the original text. Block boundaries interrupt
		// a quote. Never infer relationships across table cells or list items.
		switch t.Name.Local {
		case "content", "sub", "sup":
		case "paragraph", "br", "list", "item", "caption", "table", "thead", "tbody", "tfoot", "tr", "td", "th":
			s.content.WriteByte('\n')
		default:
			s.unsupported = true
		}
		return nil
	}
	if depth != s.depth+1 {
		return nil
	}
	switch t.Name.Local {
	case "id":
		if s.id != "" {
			return errors.New("multiple section IDs")
		}
		s.id = attribute(t, "root")
		if !keyPattern.MatchString(s.id) {
			return errors.New("invalid section ID")
		}
	case "code":
		if s.code != "" {
			return errors.New("multiple section codes")
		}
		s.code = attribute(t, "code")
		if supportedSection(s.code) && attribute(t, "codeSystem") != sectionSystem {
			return errors.New("wrong section code system")
		}
	case "text":
		if s.seenText {
			return errors.New("multiple section narratives")
		}
		s.seenText, s.textDepth = true, depth
	}
	return nil
}

// readLabel reads a bounded, explicit subset of structured product label XML.
// No XSLT, links, referenced content or external entities are resolved.
func readLabel(r io.Reader) (*LabelOrigin, map[string]labelSection, error) {
	b, err := stageBytes(r, 16<<20)
	if err != nil {
		return nil, nil, err
	}
	origin := &LabelOrigin{SHA256: fmt.Sprintf("%x", sha256.Sum256(b))}
	sections := map[string]labelSection{}
	seen := map[string]bool{}
	var stack []*sectionReader
	var path []string
	decoder := xml.NewDecoder(bytes.NewReader(b))
	invalid := errors.New("invalid or unsupported local label XML")
	root := false
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, invalid
		}
		var current *sectionReader
		if len(stack) > 0 {
			current = stack[len(stack)-1]
		}
		switch t := token.(type) {
		case xml.Directive:
			return nil, nil, invalid
		case xml.StartElement:
			if len(path) >= 80 || t.Name.Space != splNamespace {
				return nil, nil, invalid
			}
			name := t.Name.Local
			path = append(path, name)
			depth := len(path)
			if depth == 1 {
				if root || name != "document" {
					return nil, nil, invalid
				}
				root = true
			}
			if depth == 2 {
				switch name {
				case "setId":
					if origin.SetID != "" {
						return nil, nil, invalid
					}
					origin.SetID = attribute(t, "root")
					if !keyPattern.MatchString(origin.SetID) {
						return nil, nil, invalid
					}
				case "versionNumber":
					if origin.Version != 0 {
						return nil, nil, invalid
					}
					v, err := strconv.Atoi(attribute(t, "value"))
					if err != nil || v < 1 {
						return nil, nil, invalid
					}
					origin.Version = v
				}
			}
			if name == "section" {
				if depth < 5 || path[1] != "component" || path[2] != "structuredBody" || path[depth-2] != "component" || current != nil && current.textDepth != 0 {
					return nil, nil, invalid
				}
				stack = append(stack, &sectionReader{depth: depth})
			} else if current != nil {
				if err := current.child(t, depth); err != nil {
					return nil, nil, err
				}
			}
		case xml.CharData:
			if len(path) == 0 && len(bytes.TrimSpace(t)) != 0 {
				return nil, nil, invalid
			}
			if current != nil && current.textDepth != 0 {
				current.content.Write(t)
			}
		case xml.EndElement:
			depth := len(path)
			if current != nil {
				if current.textDepth == depth {
					current.textDepth = 0
				} else if current.textDepth != 0 && t.Name.Local != "content" && t.Name.Local != "sub" && t.Name.Local != "sup" {
					current.content.WriteByte('\n')
				}
				if depth == current.depth {
					if current.id != "" && seen[current.id] {
						return nil, nil, errors.New("duplicate label section ID")
					}
					seen[current.id] = true
					if supportedSection(current.code) {
						if current.id == "" || current.unsupported || strings.TrimSpace(current.content.String()) == "" {
							return nil, nil, invalid
						}
						sections[current.id] = labelSection{current.code, current.content.String()}
					}
					stack = stack[:len(stack)-1]
				}
			}
			path = path[:depth-1]
		}
	}
	if !root || len(path) != 0 || len(sections) == 0 || origin.Version == 0 || origin.SetID == "" {
		return nil, nil, invalid
	}
	return origin, sections, nil
}
