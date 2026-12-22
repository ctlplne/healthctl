package main

import (
	"bufio"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ctlplne/healthctl/internal/desktopbackup"
)

var backupFailure = errors.New("Could not save the backup. Use a new filename on a writable disk with enough space.")
var restoreFailure = errors.New("Could not restore. Check the backup and passphrase. The previous workspace is still selected.")

func passphrase() ([]byte, error) {
	pass, err := secret()
	if err != nil || len(pass) < 12 {
		return nil, errors.New("Use a passphrase of 12 to 1024 bytes.")
	}
	return pass, nil
}
func (w *workspace) backup(path string) error {
	pass, err := passphrase()
	if err != nil {
		return err
	}
	defer clear(pass)
	return w.writeBackup(path, pass)
}

func (w *workspace) writeBackup(path string, pass []byte) error {
	if w.dbStart() != nil {
		return unavailable
	}
	key := read(w.path("datakey"))
	if len(key) != 44 {
		return unavailable
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".healthctl-backup-")
	if err != nil {
		return backupFailure
	}
	defer os.Remove(f.Name())
	defer f.Close()
	cmd := w.command("pg_dump", "-Fc", "--no-owner", "--no-acl", "--exclude-table-data=public.sessions", "--exclude-table-data=public.org_login_attempts", "--exclude-table-data=public.installation_access", "--exclude-table-data=public.brief_access", "--exclude-table-data=public.consultation_briefs", "--exclude-table-data=public.visit_answer_checks", "--exclude-table-data=public.chatgpt_vault")
	stream, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return backupFailure
	}
	err = desktopbackup.SealFile(io.MultiReader(strings.NewReader(key+"\n"), stream), f, pass)
	stream.Close()
	if cmd.Wait() != nil || err != nil || f.Sync() != nil || f.Close() != nil || os.Link(f.Name(), path) != nil {
		return backupFailure
	}
	_ = w.command("psql", "-X", "-c", "INSERT INTO backup_status(id,last_attempt,last_success,last_error,destination_kind) VALUES(1,now(),now(),'','desktop_manual') ON CONFLICT (id) DO UPDATE SET last_attempt=now(),last_success=now(),last_error='',destination_kind='desktop_manual'").Run()
	return nil
}
func (w *workspace) restore(path string) error {
	pass, err := passphrase()
	if err != nil {
		return err
	}
	defer clear(pass)
	return w.readBackup(path, pass)
}

func (w *workspace) readBackup(path string, pass []byte) error {
	if err := w.importBackup(path, pass); err != nil {
		return err
	}
	if w.command("healthctl", "prepare-restore").Run() != nil {
		return errors.New("Could not prepare this database. Verify the backup and matching software in isolation. The previous selection is unchanged.")
	}
	return nil
}

// Import only into a freshly initialized, unselected database.
func (w *workspace) importBackup(path string, pass []byte) error {
	input, err := os.Open(path)
	if err != nil {
		return restoreFailure
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return restoreFailure
	}
	// Verify the entire archive and authenticated end marker before starting
	// pg_restore. Decrypt a second time directly into the fresh database.
	if desktopbackup.Stream(input, io.Discard, pass, false) != nil {
		return restoreFailure
	}
	if _, err = input.Seek(0, io.SeekStart); err != nil {
		return restoreFailure
	}
	r, out := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := desktopbackup.Stream(input, out, pass, false)
		out.CloseWithError(err)
		done <- err
	}()
	reader := bufio.NewReader(r)
	header, err := reader.ReadSlice('\n')
	if err == nil && len(header) == 45 {
		key := header[:44]
		decoded, decodeErr := base64.StdEncoding.DecodeString(string(key))
		if decodeErr == nil && len(decoded) == 32 && replace(w.path("datakey"), key) == nil {
			cmd := w.command("pg_restore", "--exit-on-error", "--single-transaction", "--no-owner", "--no-acl", "-d", "clinicalhistory")
			cmd.Stdin = reader
			err = cmd.Run()
			if err == nil {
				_, err = io.Copy(io.Discard, reader)
			}
		} else {
			err = restoreFailure
		}
	} else {
		err = restoreFailure
	}
	r.Close()
	if <-done != nil || err != nil {
		return restoreFailure
	}
	return nil
}
