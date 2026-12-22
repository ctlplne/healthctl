package medicines

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

// Staged pairs are review material only. There is deliberately no path
// from this format into the clinical engine or the compiled catalog.
type StagedPairs struct {
	Format      string       `json:"format"`
	Status      string       `json:"status"`
	Profile     string       `json:"profile"`
	Metadata    Pack         `json:"metadata"`
	TableSHA256 string       `json:"tableSha256"`
	Label       *LabelOrigin `json:"label,omitempty"`
	Pairs       []StagedPair `json:"pairs"`
}
type StagedPair struct {
	ID       string         `json:"id"`
	Row      int            `json:"row"`
	Left     string         `json:"left"`
	Right    string         `json:"right"`
	Severity string         `json:"severity"`
	Citation string         `json:"citation"`
	Quote    string         `json:"quote"`
	Section  *SectionOrigin `json:"section,omitempty"`
}

func stageBytes(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil || len(b) == 0 || int64(len(b)) > limit || !utf8.Valid(b) {
		return nil, errors.New("missing, oversized or non-UTF-8 input")
	}
	return b, nil
}

func ImportONC(metadata, rows io.Reader) ([]byte, error) {
	return stagePairs(metadata, rows, nil)
}

// ImportDailyMed accepts the XML and an independently prepared mapping.
// No free text is used to infer a pair, a severity or a clinical claim.
func ImportDailyMed(metadata, rows, document io.Reader) ([]byte, error) {
	if document == nil {
		return nil, errors.New("supply a local label document")
	}
	return stagePairs(metadata, rows, document)
}

func stagePairs(header, rows, document io.Reader) ([]byte, error) {
	meta, err := readMetadata(header)
	if err != nil {
		return nil, err
	}
	if meta.Region != "US" {
		return nil, errors.New("source region must be US")
	}
	raw, err := stageBytes(rows, 4<<20)
	if err != nil {
		return nil, err
	}
	out := StagedPairs{Format: "healthctl/medicine-pair-review-1", Status: "quarantined", Profile: "onc", Metadata: meta, TableSHA256: fmt.Sprintf("%x", sha256.Sum256(raw))}
	columns := []string{"id", "left", "right", "severity", "citation", "quote"}
	var sections map[string]labelSection
	if document != nil {
		out.Profile = "dailymed"
		out.Label, sections, err = readLabel(document)
		if err != nil {
			return nil, err
		}
		columns = append(columns, "section_id")
	}
	reader := csv.NewReader(bytes.NewReader(raw))
	fields, err := reader.Read()
	if err != nil || !slices.Equal(fields, columns) {
		return nil, fmt.Errorf("expected %s", strings.Join(columns, ","))
	}
	ids := map[string]bool{}
	pairs := map[[2]string]bool{}
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errors.New("invalid pair table")
		}
		line, _ := reader.FieldPos(0)
		p := StagedPair{ID: row[0], Row: line, Left: strings.ToLower(row[1]), Right: strings.ToLower(row[2]), Severity: row[3], Citation: row[4], Quote: row[5]}
		a, b := key(p.Left), key(p.Right)
		if b < a {
			a, b = b, a
		}
		k := [2]string{a, b}
		if !clean(row...) || !keyPattern.MatchString(p.ID) || ids[p.ID] || a == "" || a == b || pairs[k] ||
			strings.TrimSpace(p.Left) != p.Left || strings.TrimSpace(p.Right) != p.Right ||
			(p.Severity != "serious" && p.Severity != "check") || len(out.Pairs) >= 10000 {
			return nil, fmt.Errorf("invalid or duplicate interaction at row %d", line)
		}
		if document != nil {
			source, ok := sections[row[6]]
			if !ok {
				return nil, fmt.Errorf("missing supported section at row %d", line)
			}
			start := strings.Index(source.text, p.Quote)
			if start < 0 || strings.LastIndex(source.text, p.Quote) != start {
				return nil, fmt.Errorf("missing or ambiguous quotation at row %d", line)
			}
			p.Section = &SectionOrigin{ID: row[6], Code: source.code, Start: start, End: start + len(p.Quote)}
		}
		out.Pairs = append(out.Pairs, p)
		ids[p.ID], pairs[k] = true, true
	}
	if len(out.Pairs) == 0 {
		return nil, errors.New("empty pair table")
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}
