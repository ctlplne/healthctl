// healthctl-archive streams a password-encrypted desktop backup. It reads the
// password from descriptor 3 so it never appears in arguments or in the dump.
package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/ctlplne/healthctl/internal/desktopbackup"
)

const chunkSize = desktopbackup.ChunkSize

func cryptStream(src io.Reader, dst io.Writer, password []byte, seal bool) error {
	return desktopbackup.Stream(src, dst, password, seal)
}

func run() error {
	if len(os.Args) != 2 || (os.Args[1] != "seal" && os.Args[1] != "seal-file" && os.Args[1] != "open") {
		return errors.New("choose seal, seal-file or open")
	}
	input := os.NewFile(3, "passphrase")
	if input == nil {
		return errors.New("missing passphrase input")
	}
	defer input.Close()
	pass, err := bufio.NewReader(io.LimitReader(input, 1025)).ReadBytes('\n')
	if err != nil && err != io.EOF {
		return err
	}
	pass = bytes.TrimSuffix(pass, []byte("\n"))
	defer clear(pass)
	if len(pass) < 12 || len(pass) > 1024 {
		return errors.New("choose a passphrase of 12–1024 bytes")
	}
	if os.Args[1] == "seal-file" {
		if err := desktopbackup.SealFile(os.Stdin, os.Stdout, pass); err != nil {
			return err
		}
		return os.Stdout.Close()
	}
	return cryptStream(os.Stdin, os.Stdout, pass, os.Args[1] == "seal")
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
