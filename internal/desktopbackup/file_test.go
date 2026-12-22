package desktopbackup

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckedFilePublication(t *testing.T) {
	pass := []byte("temporary fictional fixture")
	data := bytes.Repeat([]byte("fictional archive payload"), 4096)
	dir := t.TempDir()
	f, err := os.CreateTemp(dir, "checked")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := SealFile(bytes.NewReader(data), f, pass); err != nil {
		t.Fatal(err)
	}
	if err := SealFile(bytes.NewReader(data), f, pass); err == nil {
		t.Fatal("reused occupied output")
	}
	var plain bytes.Buffer
	if _, err = f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	if err := Stream(f, &plain, pass, false); err != nil || !bytes.Equal(plain.Bytes(), data) {
		t.Fatal("published file unreadable or changed")
	}
	// Writes can succeed even when the packaged helper cannot read its
	// output back. That must never be reported as a checked backup.
	bad, err := os.OpenFile(filepath.Join(dir, "writeonly"), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer bad.Close()
	if err := SealFile(bytes.NewReader(data), bad, pass); err == nil {
		t.Fatal("no readback")
	}
}
