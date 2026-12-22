package buildinfo

import (
	"strings"
	"testing"
)

func TestRevision(t *testing.T) {
	valid := strings.Repeat("01ab", 10)
	if got := version(valid); got != Version+"+git."+valid {
		t.Fatal(got)
	}
	for _, bad := range []string{"", "HEAD", valid[:12], valid + " ", valid[:39] + "\n", strings.ToUpper(valid), "https://example.test", strings.Repeat("x", 40)} {
		if got := version(bad); got != Version+"+unversioned" {
			t.Fatal("did not discard invalid metadata")
		}
	}
	t.Setenv("REVISION", valid)
	if AppVersion() != version(revision) {
		t.Fatal("runtime changed the version")
	}
}
