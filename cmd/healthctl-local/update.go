package main

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ctlplne/healthctl/internal/buildinfo"
)

var revisionText = regexp.MustCompile("^[0-9a-f]{40}$")
var updateNeeded = errors.New("A different or earlier build owns this workspace. Choose Update workspace in the verified replacement. Check the backup before any rollback.")
var mismatchedBuild = errors.New("Application files are incomplete or from different builds. Obtain a verified copy of the complete app.")

// The file is a compatibility marker, not an authenticity guarantee. The
// operator must verify the package before starting it.
func packagedRevision() (string, error) {
	revision := strings.TrimSpace(read(filepath.Join(resources, "revision")))
	if !revisionText.MatchString(revision) || buildinfo.AppVersion() != buildinfo.Version+"+git."+revision {
		return "", mismatchedBuild
	}
	return revision, nil
}

func (w *workspace) sameBuild(revision string) bool {
	return revisionText.MatchString(revision) && read(w.path("revision")) == revision
}

// Keep the before-image outside the managed root so even a complete native
// uninstall leaves it intact. Compare directory identities for case-insensitive
// filesystems and parent paths reached through symbolic links.
func checkDestination(root, path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return backupFailure
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return backupFailure
	}
	managed, err := os.Stat(root)
	if err != nil {
		return invalid
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return backupFailure
	}
	for {
		info, err := os.Stat(parent)
		if err != nil || !info.IsDir() {
			return backupFailure
		}
		if os.SameFile(managed, info) {
			return errors.New("Choose a backup folder outside the workspace. Keep it with your original app.")
		}
		if parent == filepath.Dir(parent) {
			return nil
		}
		parent = filepath.Dir(parent)
	}
}

// A new controller must not run application migrations in the old database.
// Keep the old directory, a portable archive and the original selector until
// the replacement has started and passed readiness. Restore review is mandatory.
func (w *workspace) updateFrom(old *workspace, path string, pass []byte) error {
	if err := old.stopApp(); err != nil {
		return err
	}
	saved := old.writeBackup(path, pass)
	stopped := old.dbStop()
	if saved != nil {
		return errors.New("Update stopped before a backup could be verified. Keep earlier copies closed. Check the backup folder and free space.")
	}
	if stopped != nil {
		return errors.New("The original database could not stop. Keep the backup and close other copies before trying again.")
	}
	if err := w.readBackup(path, pass); err != nil {
		return errors.New("Update could not restore the backup. The original workspace remains selected. Keep earlier copies closed and check the backup with the verified replacement.")
	}
	return nil
}
