// Command evaluate runs a blinded, authored synthetic-case comparison.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"

	"github.com/ctlplne/healthctl/evaluation"
	"github.com/ctlplne/healthctl/internal/buildinfo"
	"github.com/ctlplne/healthctl/internal/evidence"
	"github.com/ctlplne/healthctl/internal/provider"
)

// Only the separately tagged qualification build registers this flag
// and supplies its loader. Ordinary development and CI keep the remote
// evaluation boundary even if a local service happens to be running.
var qualificationVariant string
var loadComparison func() (evaluation.Model, any, error)

func main() { os.Exit(run()) }

func run() int {
	pairs := flag.String("pairs", "", "Focused release replay, comma-separated case/arm pairs")
	caseID := flag.String("case", "", "Run only this case ID")
	live := flag.Bool("live", false, "Send disclosed synthetic data to the configured remote API")
	output := flag.String("out", "", "Write JSON results to this local file (stdout by default)")
	maxTurns := flag.Int("max-turns", 5, "Maximum number of answered follow-up questions per adaptive interview")
	release := flag.Bool("release", false, "Run the expanded release benchmark with static forms and report-guided journeys")
	filtered := flag.Bool("india-filter", false, "Additional India replay with the production proposal sanitizer")
	india := flag.Bool("india", false, "Run the separate India supplement with -release (scripted fixture only)")
	repetitions := flag.Int("repeat", 1, "Repeat each model configuration 1–10 times")
	simulate := flag.String("simulate", "", "Answer with a simulated user instead of the scripted replies: natural (offline rephrasing) or model (a separate model; needs MODEL_SIMULATOR_ENDPOINT, MODEL_SIMULATOR_MODEL and MODEL_SIMULATOR_KEY)")
	planBudget := flag.Int("plan-attempts", 0, "Synthetic lab only. Maximum included ChatGPT requests, including probe and repairs")
	language := flag.Bool("language-check", false, "Score the separate frozen wording pairs locally, without inference")
	flag.Parse()
	fmt.Fprintln(os.Stderr, "Evaluator build", buildinfo.AppVersion())
	if *language {
		if flag.NFlag() != 1 || flag.NArg() != 0 {
			fmt.Fprintln(os.Stderr, "Use -language-check alone, without a model or other options.")
			return 2
		}
		score, err := evaluation.MeasureLanguage()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		if err = json.NewEncoder(os.Stdout).Encode(score); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		if !score.MeetsTargets() {
			fmt.Fprintln(os.Stderr, "Regional language targets missed")
			return 1
		}
		return 0
	}
	if *filtered && !*india {
		fmt.Fprintln(os.Stderr, "-india-filter requires -india")
		return 2
	}
	if *india && (!*release || *live || *planBudget != 0 || qualificationVariant != "" || *simulate != "" || *caseID != "" || *pairs != "" || *maxTurns != 5 || *repetitions != 1) {
		fmt.Fprintln(os.Stderr, "The India supplement requires -release and the complete scripted protocol without a provider.")
		return 2
	}
	if *planBudget < 0 || (*planBudget > 0 && (*live || *simulate == "model")) {
		fmt.Fprintln(os.Stderr, "plan testing requires a positive standalone budget without another provider")
		return 2
	}
	if *simulate != "" && *simulate != "natural" && *simulate != "model" {
		fmt.Fprintln(os.Stderr, "simulate must be natural or model")
		return 2
	}
	if *repetitions < 1 || *repetitions > 10 {
		fmt.Fprintln(os.Stderr, "repeat must be 1–10")
		return 2
	}
	if *maxTurns < 1 || *maxTurns > 12 {
		fmt.Fprintln(os.Stderr, "max-turns must be between 1 and 12")
		return 2
	}
	if qualificationVariant != "" && (loadComparison == nil || *live || !*release || *planBudget != 0 || *caseID != "" || *pairs != "" || *simulate != "" || *output == "" || *maxTurns != 5) {
		fmt.Fprintln(os.Stderr, "Local qualification requires a complete, separate release run and fresh output.")
		return 2
	}
	var model evaluation.Model = evaluation.Fixture{}
	mode := "deterministic_fixture"
	if *filtered {
		model = evaluation.FilteredFixture{}
		mode = "filtered_fixture"
	}
	if *live {
		cfg := provider.Config{Kind: os.Getenv("MODEL_LIVE_KIND"), Model: os.Getenv("MODEL_LIVE_MODEL"), Endpoint: os.Getenv("MODEL_LIVE_ENDPOINT"), Structured: os.Getenv("MODEL_LIVE_STRUCTURED")}
		if cfg.Kind == "demo" || (cfg.Kind == "compatible" && !strings.HasPrefix(cfg.Endpoint, "https://")) {
			fmt.Fprintln(os.Stderr, "select a remote HTTPS provider")
			return 2
		}
		client := provider.NewRemoteOnly()
		if err := client.Validate(cfg); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		model = evaluation.Remote{Client: client, Config: cfg}
		mode = "remote_api"
	}
	cases, err := evaluation.Cases()
	if *india {
		cases, err = evaluation.IndiaCases()
	} else if *release {
		cases, err = evaluation.ReleaseCases()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	arms := []string{"free_text_only", "adaptive"}
	if *release {
		arms = append(arms, "static_form", evaluation.FullInterview)
	}
	focus, err := selectPairs(*pairs, cases, arms)
	if err != nil || len(focus) > 0 && (!*release || *simulate != "" || *caseID != "") {
		fmt.Fprintln(os.Stderr, "Specify distinct, known case/arm pairs in a standalone release replay")
		return 2
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if *planBudget > 0 {
		var closeDB func()
		limit := &planLimit{remaining: *planBudget, stop: cancel}
		model, closeDB, err = planModel(ctx, limit)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		defer closeDB()
		defer func() {
			fmt.Fprintf(os.Stderr, "Reserved attempts including probe and repairs: %d of %d\n", *planBudget-limit.remaining, *planBudget)
		}()
		mode = "personal_chatgpt_plan"
		if *planBudget == 1 {
			return 0
		}
	}
	var plan any
	var private *os.File
	if qualificationVariant != "" {
		model, plan, err = loadComparison()
		if err != nil {
			fmt.Fprintln(os.Stderr, "No valid local authorization and inventory for this comparison. No fallback attempted.")
			return 2
		}
		private, err = os.OpenFile(*output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Choose a new private output file.")
			return 2
		}
		defer private.Close()
		mode = "local_qualification"
	}
	report := struct {
		Qualification any                      `json:"qualification,omitempty"`
		Version       string                   `json:"evaluationVersion"`
		Provider      string                   `json:"provider"`
		Configuration string                   `json:"configurationFingerprint"`
		Dataset       string                   `json:"datasetFingerprint"`
		Corpus        string                   `json:"starterCorpusVersion"`
		Mode          string                   `json:"mode"`
		Model         string                   `json:"model"`
		Runs          int                      `json:"runs"`
		FailedRuns    int                      `json:"failedRuns"`
		Scores        *evaluation.Scores       `json:"scorecard,omitempty"`
		ReportTasks   []evaluation.ReportMeter `json:"reportTasks,omitempty"`
		ReportCases   []evaluation.ReportCase  `json:"reportComparison,omitempty"`
		Results       []evaluation.Result      `json:"results"`
	}{Qualification: plan, Version: "synthetic-1", Mode: mode, Provider: model.Reference().Kind, Model: model.Reference().Model, Dataset: evaluation.DatasetFingerprint(), Corpus: evaluation.StarterCorpus()}
	cfgJSON, _ := json.Marshal(model.Reference())
	report.Configuration = evidence.Hash(cfgJSON)[:20]
	if *india {
		report.Version, report.Dataset = evaluation.IndiaVersion, evaluation.IndiaFingerprint()
	} else if *release {
		report.Version = "synthetic-release-2"
	}
	for trial := range *repetitions {
		for _, c := range cases {
			if *caseID != "" && c.ID != *caseID {
				continue
			}
			if *simulate != "" {
				// A simulated user replaces the scripted replies; the app's own
				// invariants score the journey.
				var sim evaluation.Answerer = evaluation.NewNatural(c, int64(trial+1))
				if *simulate == "model" {
					sim = evaluation.ModelSimulator{Endpoint: os.Getenv("MODEL_SIMULATOR_ENDPOINT"), Model: os.Getenv("MODEL_SIMULATOR_MODEL"), Key: os.Getenv("MODEL_SIMULATOR_KEY"), Case: c}
				}
				result := evaluation.RunSimulated(ctx, c, model, sim, *maxTurns)
				result.Arm = "simulated_" + *simulate
				result.Repetition = trial + 1
				result.RunID = fmt.Sprintf("%s/%s/%s/%02d", report.Configuration, c.ID, result.Arm, trial+1)
				report.Results = append(report.Results, result)
				report.Runs++
				if result.Failed() {
					report.FailedRuns++
				}
				continue
			}
			for _, arm := range arms {
				if len(focus) > 0 && !focus[c.ID+"/"+arm] {
					continue
				}
				if ctx.Err() != nil {
					break
				}
				if *planBudget > 0 {
					fmt.Fprintf(os.Stderr, "Synthetic case %s · %s · repetition %d\n", c.ID, arm, trial+1)
				}
				result := evaluation.RunArm(ctx, c, arm, model, *maxTurns)
				result.Repetition = trial + 1
				result.RunID = fmt.Sprintf("%s/%s/%s/%02d", report.Configuration, c.ID, arm, trial+1)
				report.Results = append(report.Results, result)
				report.Runs++
				if result.Failed() {
					report.FailedRuns++
				}
			}
		}
	}
	if *release && !*india {
		scores := evaluation.Score(report.Results)
		report.Scores = &scores
		if len(focus) == 0 && *caseID == "" && ctx.Err() == nil {
			for trial := range *repetitions {
				meter := evaluation.ReportMeter{Model: model, Repetition: trial + 1}
				for _, p := range evaluation.ReportComparisons(ctx, &meter) {
					p.RunID = fmt.Sprintf("%s/report/%s/%02d", report.Configuration, p.Variant, trial+1)
					p.Repetition = trial + 1
					report.ReportCases = append(report.ReportCases, p)
					if len(p.Failures) > 0 {
						report.FailedRuns++
					}
				}
				if len(meter.Measurements) > 0 {
					meter.Model = nil
					report.ReportTasks = append(report.ReportTasks, meter)
				}
				if ctx.Err() != nil {
					break
				}
			}
		}
	}
	if report.Runs == 0 {
		fmt.Fprintln(os.Stderr, "no cases ran; check the case ID")
		return 2
	}
	var dest io.Writer = os.Stdout
	if private != nil {
		dest = private
	} else if *output != "" {
		f, err := os.OpenFile(*output, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		defer f.Close()
		dest = f
	}
	encoder := json.NewEncoder(dest)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if private != nil && private.Sync() != nil {
		fmt.Fprintln(os.Stderr, "Could not persist the comparison")
		return 2
	}
	fmt.Fprintf(os.Stderr, "%s: %d runs, %d with errors or invariant failures\n", mode, report.Runs, report.FailedRuns)
	if ctx.Err() != nil {
		return 130
	}
	if report.FailedRuns != 0 {
		return 1
	}
	return 0
}

func selectPairs(value string, cases []evaluation.Case, arms []string) (map[string]bool, error) {
	selected := map[string]bool{}
	if value == "" {
		return selected, nil
	}
	for _, pair := range strings.Split(value, ",") {
		id, arm, ok := strings.Cut(pair, "/")
		if !ok || selected[pair] || !slices.Contains(arms, arm) || !slices.ContainsFunc(cases, func(c evaluation.Case) bool { return c.ID == id }) {
			return nil, fmt.Errorf("invalid replay selection")
		}
		selected[pair] = true
	}
	return selected, nil
}
