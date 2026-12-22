// healthctl-bundle verifies and stages local packages. It never runs an update.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ctlplne/healthctl/internal/offline"
)

func main() {
	source := flag.String("from", "", "local folder with release.json and release.sig")
	dest := flag.String("to", "", "new private staging directory")
	key := flag.String("trusted-public", "", "independently provisioned Ed25519 public key in hex")
	platform := flag.String("platform", "", "expected deployment platform")
	channel := flag.String("channel", "", "expected release or content channel")
	after := flag.Int64("after", -1, "highest accepted sequence from independent operator inventory (zero for first install)")
	modelAction := flag.String("model-action", "", "isolated qualification inventory only: import, verify or remove")
	pin := flag.String("release-sha256", "", "operator-approved SHA-256 of the exact model manifest")
	prepare := flag.Bool("prepare", false, "create an unsigned software or content inventory of the named files for review")
	revision := flag.String("revision", "", "for preparation, 40-character source revision")
	sequence := flag.Int64("sequence", 0, "for preparation, next operator sequence")
	expires := flag.String("expires", "", "for preparation, UTC end of validity in RFC3339")
	flag.Parse()
	if *prepare {
		end, err := time.Parse(time.RFC3339, *expires)
		if err != nil || *dest != "" || *modelAction != "" || *after != -1 || *key != "" || *pin != "" ||
			offline.Prepare(*source, *platform, *channel, *revision, *sequence, time.Now(), end, flag.Args()) != nil {
			fmt.Fprintln(os.Stderr, "Inventory preparation failed. Provide a fresh directory of approved components, explicit basenames, channel, platform, revision, sequence and future expiration.")
			os.Exit(1)
		}
		fmt.Println("Created unsigned release.json. Review the exact files and bytes before independent signing. Nothing was activated.")
		return
	}
	if *revision != "" || *sequence != 0 || *expires != "" {
		fmt.Fprintln(os.Stderr, "Preparation parameters are only valid with -prepare.")
		os.Exit(2)
	}
	if *modelAction != "" {
		if flag.NArg() != 0 || offline.ModelInventory(*modelAction, *source, *dest, *key, *channel, *platform, *pin, *after, time.Now()) != nil {
			fmt.Fprintln(os.Stderr, "Model inventory operation failed. Check the reviewed manifest, site signature, variant, path, platform, approval window and component digests. Keep the task disabled.")
			os.Exit(1)
		}
		fmt.Printf("Completed %s for %s, manifest %s. No runtime was started or qualified.\n", *modelAction, *channel, *pin)
		return
	}
	if strings.HasPrefix(*channel, "medgemma-") || *pin != "" {
		fmt.Fprintln(os.Stderr, "Use a separate, approved model inventory.")
		os.Exit(2)
	}
	if *source == "" || *dest == "" || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	result, err := offline.Stage(*source, *dest, *key, *channel, *platform, *after, time.Now())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("Staged %d components for %s at %s, sequence %d. Verify platform signatures, approvals, backup and rollback before activation.\n", len(result.Files), result.Platform, result.Revision, result.Sequence)
}
