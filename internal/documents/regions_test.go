package documents

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const tsvPage = "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext\n1\t1\t0\t0\t0\t0\t0\t0\t1200\t300\t-1\t\n"
const tsvRow = "4\t1\t1\t1\t1\t0\t10\t20\t400\t45\t-1\t\n5\t1\t1\t1\t1\t1\t11\t22\t105\t35\t90\tFictional\n5\t1\t1\t1\t1\t2\t128\t22\t55\t35\t75\t1.8\n"

func TestOCRRegions(t *testing.T) {
	key := lineKey("Fictional   1.8")
	region := parseRegions(tsvPage + tsvRow)[key]
	if region == nil || region.X != 10 || region.Y != 20 || region.Width != 400 || region.Height != 45 || region.PageWidth != 1200 || region.PageHeight != 300 {
		t.Fatal(region)
	}
	for name, input := range map[string]string{
		"duplicate":      tsvPage + tsvRow + tsvRow,
		"missing page":   tsvRow,
		"oversize":       tsvPage + strings.Repeat(" ", 1<<20),
		"outside":        tsvPage + strings.Replace(tsvRow, "400", "1400", 1),
		"negative":       tsvPage + strings.Replace(tsvRow, "128", "-1", 1),
		"misplaced word": tsvPage + strings.Replace(tsvRow, "128", "780", 1),
		"missing line":   tsvPage + strings.Replace(tsvRow, "4\t1", "5\t1", 1),
		"wrong page":     tsvPage + strings.Replace(tsvRow, "5\t1", "5\t2", 1),
		"wrong decimal":  tsvPage + strings.Replace(tsvRow, "1.8", "18", 1),
	} {
		if parseRegions(input)[key] != nil {
			t.Errorf("trusted %s", name)
		}
	}
}

func TestRecognitionOutputs(t *testing.T) {
	for _, tc := range []struct {
		suffix string
		boxes  bool
	}{
		{"", false}, {"\x00" + tsvPage + tsvRow, true}, {"\x00" + tsvPage + tsvRow + tsvRow, false}, {"\x00malformed", false},
	} {
		text, boxes := nativePage("Fictional 1.8" + tc.suffix)
		if text != "Fictional 1.8" || (boxes[text] != nil) != tc.boxes {
			t.Fatal("text or region changed")
		}
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "page.txt")
	if _, err := readOutput(dir); err == nil {
		t.Fatal("accepted directory")
	}
	if _, err := readOutput(path); err == nil {
		t.Fatal("missing output accepted")
	}
	for _, size := range []int{0, 1 << 20, 1<<20 + 1} {
		if err := os.WriteFile(path, []byte(strings.Repeat("x", size)), 0600); err != nil {
			t.Fatal(err)
		}
		value, err := readOutput(path)
		if size > 1<<20 {
			if err == nil || value != "" {
				t.Fatal("oversized reader output accepted")
			}
		} else if err != nil || len(value) != size {
			t.Fatal("valid text lost", err)
		}
	}
}
