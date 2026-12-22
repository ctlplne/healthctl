package documents

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
)

// Keep the reader's authoritative plain text and optional coordinates
// from one recognition. Never infer the words or their order from boxes.
// Use the text-only path when the caller's time budget is nearly spent.
func recognizePage(ctx context.Context, source string) (string, map[string]*clinical.PageRegion, error) {
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) < 8*time.Second {
		text, err := recognize(ctx, source, false)
		return text, nil, err
	}
	if bundledReader == "mac" {
		out, err := native(ctx, "page", source)
		if err != nil {
			return "", nil, err
		}
		text, regions := nativePage(out)
		return text, regions, nil
	}
	// Use a different private directory for every page, including successive
	// renderings of the same PDF. Never read remnants from an earlier page.
	dir, err := os.MkdirTemp(filepath.Dir(source), "recognition-")
	if err != nil {
		return "", nil, ErrUnreadable
	}
	defer os.RemoveAll(dir)
	base := filepath.Join(dir, "page")
	if _, err := run(ctx, "tesseract", source, base, "-l", "eng", "--psm", "6",
		"-c", "tessedit_create_txt=1", "-c", "tessedit_create_tsv=1"); err != nil {
		return "", nil, err
	}
	text, err := readOutput(base + ".txt")
	if err != nil {
		return "", nil, err
	}
	tsv, _ := readOutput(base + ".tsv")
	return text, parseRegions(tsv), nil
}

// Each local output has the same one MiB read limit as the stdout path.
func readOutput(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return "", ErrUnreadable
	}
	f, err := os.Open(path)
	if err != nil {
		return "", ErrUnreadable
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil || int64(len(data)) != info.Size() {
		return "", ErrUnreadable
	}
	return string(data), nil
}

func nativePage(out string) (string, map[string]*clinical.PageRegion) {
	text, tsv, _ := strings.Cut(out, "\x00")
	return text, parseRegions(tsv)
}

func lineKey(line string) string { return strings.Join(strings.Fields(line), " ") }

// Tesseract level 1 gives page bounds. Associate each level-4 line only
// with its own level-5 words. Reject incomplete pages and repeated text.
func parseRegions(tsv string) map[string]*clinical.PageRegion {
	if len(tsv) > 1<<20 {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(tsv, "\n"), "\n")
	if len(lines) < 3 || strings.TrimSuffix(lines[0], "\r") != "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext" {
		return nil
	}
	out := make(map[string]*clinical.PageRegion)
	var width, height int
	var current *clinical.PageRegion
	var group string
	var words []string
	flush := func() {
		if current != nil && len(words) > 0 {
			key := strings.Join(words, " ")
			if _, ok := out[key]; ok {
				out[key] = nil
			} else {
				out[key] = current
			}
		}
		current = nil
		words = nil
	}
	for i, line := range lines[1:] {
		col := strings.Split(strings.TrimSuffix(line, "\r"), "\t")
		if len(col) != 12 || col[1] != "1" {
			return nil
		}
		var dims [4]int
		for k := range dims {
			n, err := strconv.Atoi(col[6+k])
			if err != nil || n < 0 || n > 24000000 {
				return nil
			}
			dims[k] = n
		}
		x, y, w, h := dims[0], dims[1], dims[2], dims[3]
		if i == 0 {
			if col[0] != "1" || x != 0 || y != 0 || w < 1 || h < 1 || int64(w)*int64(h) > 24000000 {
				return nil
			}
			width, height = w, h
			continue
		}
		if w == 0 || h == 0 || x+w > width || y+h > height {
			return nil
		}
		key := strings.Join(col[2:5], "/")
		switch col[0] {
		case "2", "3":
			flush()
		case "4":
			flush()
			group = key
			current = &clinical.PageRegion{X: x, Y: y, Width: w, Height: h, PageWidth: width, PageHeight: height}
		case "5":
			if current == nil || group != key || x < current.X || x+w > current.X+current.Width || y < current.Y || y+h > current.Y+current.Height {
				return nil
			}
			if word := lineKey(col[11]); word != "" {
				words = append(words, word)
			}
		default:
			return nil
		}
	}
	flush()
	return out
}
