//go:build qualification

package main

import (
	"flag"
	"os"
	"runtime"
	"time"

	"github.com/ctlplne/healthctl/evaluation"
	"github.com/ctlplne/healthctl/internal/offline"
	"github.com/ctlplne/healthctl/internal/provider"
)

// Inject the frozen revision only in the separate, post-entry build.
var comparisonRevision string

func init() {
	flag.StringVar(&qualificationVariant, "qualification", "", "approved local comparison variant")
	loadComparison = prepareComparison
}
func prepareComparison() (evaluation.Model, any, error) {
	root := os.Getenv("HEALTHCTL_M8_INVENTORY")
	variant := qualificationVariant
	pin := os.Getenv("HEALTHCTL_M8_MANIFEST")
	key := os.Getenv("HEALTHCTL_M8_TRUSTED_PUBLIC")
	format := os.Getenv("HEALTHCTL_M8_FORMAT")
	platform := runtime.GOOS + "-" + runtime.GOARCH
	baseline := os.Getenv("HEALTHCTL_M8_BASELINE")
	approval := os.Getenv("HEALTHCTL_M8_APPROVAL")
	if comparisonRevision == "" || approval == "" || baseline == "" || os.Getenv("HEALTHCTL_M8_SCOPE") != "approved-disconnected-synthetic" || (format != "native" && format != "prompt") {
		return nil, nil, provider.ErrRouting
	}
	dataset := evaluation.DatasetFingerprint()
	read := func() (offline.ComparisonPlan, error) {
		return offline.ComparisonSettings(root, key, variant, platform, pin, comparisonRevision, dataset, baseline, time.Now())
	}
	plan, err := read()
	if err != nil || plan.ApprovalRecord != approval || offline.ModelInventory("verify", "", root, key, variant, platform, pin, -1, time.Now()) != nil {
		return nil, nil, provider.ErrRouting
	}
	client, cfg, err := provider.NewQualification(plan.LoopbackPort, plan.ServedModel, format, func() bool {
		check, err := read()
		return err == nil && check == plan
	})
	if err != nil {
		return nil, nil, err
	}
	return evaluation.Remote{Client: client, Config: cfg}, map[string]any{
		"variant": variant, "revision": comparisonRevision, "manifest": pin, "format": format, "platform": platform,
		"baseline": baseline, "runtime": plan.Runtime, "hardware": plan.Hardware, "weightRevision": plan.WeightRevision,
		"templateSHA256": plan.TemplateSHA256, "precision": plan.Precision, "quantization": plan.Quantization, "contextTokens": plan.ContextTokens,
		"concurrency": plan.Concurrency, "memoryMiB": plan.MemoryMiB,
	}, nil
}
