package desktopbackup

import (
	"errors"
	"io"
	"os"
)

// SealFile writes only to an empty temporary regular file. Authenticate the
// bytes read back through the same descriptor before publishing the archive.
// The caller owns the file, checks the producer and closes before linking.
func SealFile(src io.Reader, tmp *os.File, password []byte) error {
	info, err := tmp.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != 0 {
		return errors.New("choose an empty temporary backup file")
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := Stream(src, tmp, password, true); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return Stream(tmp, io.Discard, password, false)
}
