package documents

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/ctlplne/healthctl/internal/printtools"
)

// Set by the native packagers. Never search PATH for a replacement if
// part of the package is missing. Other builds retain the Poppler tools.
var bundledReader string
var windowsReaderHash string

var windowsRoot = sync.OnceValues(func() (string, error) {
	executable, err := os.Executable()
	if err != nil || windowsReaderHash == "" {
		return "", printtools.Missing
	}
	root := filepath.Join(filepath.Dir(executable), "reader")
	got, err := printtools.Inventory(root)
	if err != nil || got != windowsReaderHash {
		return "", printtools.Missing
	}
	return root, nil
})

func readerCommand(name string, args []string) (string, []string, error) {
	switch bundledReader {
	case "", "mac":
		return name, args, nil
	case "windows":
		root, err := windowsRoot()
		if err != nil {
			return "", nil, err
		}
		return printtools.Resolve(root, name, args)
	default:
		return "", nil, printtools.Missing
	}
}

func native(ctx context.Context, operation string, args ...string) (string, error) {
	executable, err := os.Executable()
	if err != nil || bundledReader != "mac" || !filepath.IsAbs(executable) {
		return "", ErrUnreadable
	}
	path := filepath.Join(filepath.Dir(executable), "healthctl-reader")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("The packaged report reader is missing. Check the application copy or paste a transcription.")
	}
	return run(ctx, path, append([]string{operation}, args...)...)
}

func recognize(ctx context.Context, src string, regions bool) (string, error) {
	if bundledReader == "mac" {
		if regions {
			return native(ctx, "regions", src)
		}
		return native(ctx, "ocr", src)
	}
	args := []string{src, "stdout", "-l", "eng", "--psm", "6"}
	if regions {
		args = append(args, "tsv")
	}
	return run(ctx, "tesseract", args...)
}

func pdfInfo(ctx context.Context, src string) (string, error) {
	if bundledReader == "mac" {
		return native(ctx, "count", src)
	}
	return run(ctx, "pdfinfo", src)
}

func pdfText(ctx context.Context, src, n string) (string, error) {
	if bundledReader == "mac" {
		return native(ctx, "text", src, n)
	}
	return run(ctx, "pdftotext", "-f", n, "-l", n, "-layout", "-enc", "UTF-8", src, "-")
}

func render(ctx context.Context, src, n, size, out string) error {
	if bundledReader == "mac" {
		_, err := native(ctx, "render", src, n, size, out)
		return err
	}
	_, err := run(ctx, "pdftoppm", "-f", n, "-l", n, "-singlefile", "-scale-to", size, "-png", src, out)
	return err
}

func imagePages(ctx context.Context, src string, count int) (map[int]bool, error) {
	visual := map[int]bool{}
	if bundledReader == "mac" {
		list, err := native(ctx, "images", src)
		if err != nil {
			return nil, err
		}
		for _, item := range strings.Fields(list) {
			n, err := strconv.Atoi(item)
			if err != nil || n < 1 || n > count {
				return nil, ErrUnreadable
			}
			visual[n] = true
		}
		return visual, nil
	}
	listed, err := run(ctx, "pdfimages", "-list", src)
	if err != nil {
		return nil, err
	}

	for _, line := range strings.Split(listed, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[2] != "image" {
			continue
		}
		pn, _ := strconv.Atoi(fields[0])
		width, _ := strconv.Atoi(fields[3])
		height, _ := strconv.Atoi(fields[4])
		if width >= 500 && height >= 300 || width >= 300 && height >= 500 {
			visual[pn] = true
		}
	}
	return visual, nil
}
