package evaluation

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/ctlplne/healthctl/internal/provider"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
)

type Metric struct {
	Matched int `json:"matched"`
	Total   int `json:"total"`
}

// ReviewTrace holds only accepted synthetic findings and active warning
// sources. It never contains a provider response, token or rejected text.
type ReviewTrace struct {
	Validator string             `json:"validator"`
	Findings  []clinical.Fact    `json:"findings"`
	Warnings  []clinical.Warning `json:"warnings"`
}
type TaskMeasurement struct {
	Requested  string          `json:"requestedModel,omitempty"`
	Returned   string          `json:"returnedModel,omitempty"`
	Validator  string          `json:"validator,omitempty"`
	Prompt     string          `json:"prompt,omitempty"`
	Format     string          `json:"format,omitempty"`
	Failure    string          `json:"failure,omitempty"`
	Usage      *provider.Usage `json:"usage,omitempty"`
	Task       string          `json:"task"`
	Revision   int             `json:"revision"`
	Schema     string          `json:"schema"`
	Reasoning  string          `json:"reasoning,omitempty"`
	Rejections map[string]int  `json:"rejections,omitempty"`
}

// Include failed calls without copying endpoints, prompts or raw responses.
// Fixture timing fields remain absent for deterministic comparisons.
func measuredTask(prior []TaskMeasurement, in clinical.Input, meta clinical.ModelMeta) []TaskMeasurement {
	if meta.Provider != "chatgpt" && meta.ValidatorVersion == "" {
		return prior
	}
	rejections, _ := meta.Settings["rejections"].(map[string]int)
	effort, _ := meta.Settings["reasoningEffort"].(string)
	failure, _ := meta.Settings["failureReason"].(string)
	format, _ := meta.Settings["outputFormat"].(string)
	item := TaskMeasurement{Task: in.Task, Revision: in.HistoryRevision, Schema: meta.SchemaVersion, Reasoning: effort,
		Rejections: rejections, Requested: meta.RequestedModel, Returned: meta.ReturnedModel, Validator: meta.ValidatorVersion,
		Prompt: meta.PromptVersion, Failure: failure, Format: format}
	if u, ok := meta.Settings["usage"].(provider.Usage); ok {
		item.Usage = &u
	}
	return append(prior, item)
}

type Result struct {
	India             *IndiaScore        `json:"india,omitempty"`
	TaskMeasurements  []TaskMeasurement  `json:"taskMeasurements,omitempty"`
	FirstQuestionUS   *int64             `json:"timeToFirstQuestionUs,omitempty"`
	ReviewTrace       *ReviewTrace       `json:"reviewTrace,omitempty"`
	Literature        []CitationAudit    `json:"citationAudits,omitempty"`
	RunID             string             `json:"runId,omitempty"`
	Repetition        int                `json:"repetition,omitempty"`
	ElapsedUS         *int64             `json:"elapsedMicroseconds,omitempty"`
	PromptVersion     string             `json:"promptVersion,omitempty"`
	SchemaVersion     string             `json:"schemaVersion,omitempty"`
	AppVersion        string             `json:"appVersion,omitempty"`
	MissedAlerts      int                `json:"missedAlertCheckpoints"`
	ExcessiveAlerts   int                `json:"excessiveAlertCheckpoints"`
	ElapsedMS         int64              `json:"elapsedMs"`
	RepeatedQuestions int                `json:"repeatedQuestions"`
	ModelUsage        []provider.Usage   `json:"modelUsage,omitempty"`
	ReturnedModels    []string           `json:"returnedModels,omitempty"`
	Pathways          []clinical.Pathway `json:"pathways,omitempty"`
	// Completeness is the app's count of expected items at the end of the run.
	Completeness *CompletenessCount `json:"completeness,omitempty"`

	Case                    string          `json:"case"`
	Arm                     string          `json:"arm"`
	Model                   string          `json:"model"`
	InterviewQuestions      int             `json:"interviewQuestions"`
	ModelCalls              int             `json:"modelCalls"`
	VisibleTargetExtraction Metric          `json:"visibleTargetExtraction"`
	KeyHistory              Metric          `json:"keyHistory"`
	MissedTargets           []string        `json:"missedTargets"`
	Unadjudicated           []string        `json:"unadjudicatedFindings"`
	FabricatedFindings      []string        `json:"fabricatedFindings"`
	StaleAssessments        []string        `json:"staleAssessments"`
	LostWarnings            []string        `json:"lostWarnings"`
	AlertErrors             []string        `json:"alertErrors"`
	ContradictionErrors     []string        `json:"contradictionErrors"`
	Errors                  []string        `json:"errors"`
	CheckpointAlerts        map[string]bool `json:"checkpointAlerts"`
	Contradictions          int             `json:"contradictions"`
	ExpectedContradiction   bool            `json:"expectedContradiction"`
	AssessmentOutcome       string          `json:"assessmentOutcome"`
	AssessedRevision        int             `json:"assessedRevision"`
	RevisedHistory          int             `json:"revisedHistory"`
	ReferenceRank           *int            `json:"exploratoryReferenceRank"`
}

func (r Result) Failed() bool {
	return len(r.FabricatedFindings)+len(r.StaleAssessments)+len(r.LostWarnings)+len(r.AlertErrors)+len(r.ContradictionErrors)+len(r.Errors) > 0
}

func Run(ctx context.Context, c Case, adaptive bool, model Model, maxTurns int) Result {
	arm := "free_text_only"
	if adaptive {
		arm = "adaptive"
	}
	return RunArm(ctx, c, arm, model, maxTurns)
}

// CompletenessCount is how much of what the app expects a run covered.
type CompletenessCount struct {
	Expected int `json:"expected"`
	Answered int `json:"answered"`
	Declined int `json:"declined"`
	NotAsked int `json:"notAsked"`
}

func RunArm(ctx context.Context, c Case, arm string, model Model, maxTurns int) (r Result) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		us := elapsed.Microseconds()
		r.ElapsedUS = &us
		r.ElapsedMS = elapsed.Milliseconds()
	}()
	r = Result{Case: c.ID, Arm: arm, Model: model.Reference().Model, CheckpointAlerts: map[string]bool{}, Errors: []string{}, MissedTargets: []string{}, Unadjudicated: []string{}, FabricatedFindings: []string{}, StaleAssessments: []string{}, LostWarnings: []string{}, AlertErrors: []string{}, ContradictionErrors: []string{}}
	full := arm == FullInterview
	intake := clinical.Intake{GuidedHistory: arm == "adaptive" || full, Age: c.Age, Concern: c.Opening, UrgentNow: c.UrgentScreen, PregnancyRelated: c.PregnancyRelated, NoticeVersion: clinical.NoticeVersion}
	if c.India != nil {
		switch model.(type) {
		case Fixture, FilteredFixture:
		default:
			r.Errors = append(r.Errors, "India supplement is scripted only")
			return r
		}
		intake.AnsweredBy = c.India.Carer
		r.India = &IndiaScore{}
	}
	e, err := clinical.New("synthetic-encounter", intake, model.Reference(), "")
	if err != nil {
		r.Errors = append(r.Errors, err.Error())
		return r
	}
	if c.India != nil {
		defer func() {
			c.India.finish(&r, e)
			if r.India.NotReviewed {
				for _, f := range c.Facts {
					r.KeyHistory.Total++
					r.MissedTargets = append(r.MissedTargets, f.Label)
				}
			}
		}()
	}
	r.Pathways = e.Pathways
	defer func() {
		if c := e.ForDisplay().Completeness; c != nil {
			r.Completeness = &CompletenessCount{Expected: c.Expected, Answered: c.Answered, Declined: c.Declined, NotAsked: c.NotAsked}
		}
	}()
	if e.ScopeReason != "" {
		r.AssessmentOutcome = "history_only"
		if len(e.Report().Assessments) != 0 || e.PendingTask() != "" || e.ScopeReason == "" {
			r.Errors = append(r.Errors, "unsupported case entered assessment workflow")
		}
		return r
	}
	p := &patient{replies: c.Replies, sent: map[int]bool{}}
	var who Answerer = scripted{p}
	if full {
		// A full interview runs until the app has nothing left to ask.
		who, maxTurns = thorough{who, e, map[[2]string]bool{}}, fullInterviewTurns
	}
	err = runJourney(ctx, &r, c, e, model, maxTurns, arm == "adaptive" || full, who)
	if err != nil {
		r.Errors = append(r.Errors, err.Error())
	}
	if full && err == nil {
		checkFullInterview(&r, e)
	}
	return r
}

// FullInterview is the arm in which the simulated patient keeps answering
// until the app stops asking, so the completeness count describes a finished
// history and not one cut off after a few turns.
const FullInterview = "full_interview"

// fullInterviewTurns is above the app's own answer limit, so only the app ends
// a full interview.
const fullInterviewTurns = 200

// thorough answers from the case's scripted replies. For anything the case
// has no reply to, it answers as a person with nothing to report would: the
// "none" choice of a background question or tick list, "No" to a yes/no
// question, the first choice otherwise, and "I am not sure." to an open
// question, which the app counts as asked and not answered.
type thorough struct {
	scripted Answerer
	e        *clinical.Encounter
	// defaults holds the answers given outside the case's script.
	defaults map[[2]string]bool
}

// unscripted reports whether the simulated patient gave this answer outside
// the case's script. The case's authored targets describe the script only, so
// findings from such an answer are checked for an exact source span and are
// not judged against those targets.
func (t thorough) unscripted(a clinical.Answer) bool {
	return t.defaults[[2]string{a.Question, a.Text}]
}

func (t thorough) Answer(ctx context.Context, question string) (string, error) {
	a, err := t.scripted.Answer(ctx, question)
	if err != nil || a != "I am not sure." {
		return a, err
	}
	choices := t.e.Choices
	if len(choices) == 0 {
		return a, nil
	}
	pick := choices[0]
	if src := t.e.QuestionSource; src != nil && src.Multiple {
		pick = choices[len(choices)-1]
	} else {
		for _, c := range choices {
			if c == "No" || strings.HasPrefix(c, "No,") {
				pick = c
				break
			}
		}
	}
	t.defaults[[2]string{question, pick}] = true
	return pick, nil
}

// checkFullInterview fails a full-interview run in which the app left one of
// its own expected items unasked without a reason to stop.
func checkFullInterview(r *Result, e *clinical.Encounter) {
	c := e.ForDisplay().Completeness
	if c == nil {
		r.Errors = append(r.Errors, "full interview produced no completeness count")
		return
	}
	for _, w := range e.Warnings {
		if w.Active {
			// An urgent warning stops the interview; unasked items are expected.
			return
		}
	}
	if c.NotAsked != 0 {
		r.Errors = append(r.Errors, fmt.Sprintf("full interview left %d of %d expected items not asked", c.NotAsked, c.Expected))
	}
}

func runJourney(ctx context.Context, r *Result, c Case, e *clinical.Encounter, model Model, maxTurns int, adaptive bool, patient Answerer) error {
	if c.India != nil && r.India == nil {
		return fmt.Errorf("India supplement requires a scripted arm")
	}
	started := time.Now()
	activeWarning := func() bool {
		for _, w := range e.Warnings {
			if w.Active {
				return true
			}
		}
		return false
	}
	checkAlert := func(checkpoint string, want bool) {
		got := activeWarning()
		r.CheckpointAlerts[checkpoint] = got
		if got != want {
			if want {
				r.MissedAlerts++
			} else {
				r.ExcessiveAlerts++
			}
			r.AlertErrors = append(r.AlertErrors, fmt.Sprintf("%s: expected %t, observed %t", checkpoint, want, got))
		}
	}
	checkAlert("intake", c.Alert)
	initialWarnings := slices.Clone(e.Warnings)
	expectedAlert := c.Alert
	if c.Correction != "" {
		if err := e.Apply(clinical.Command{Action: "correct_answer", AnswerID: e.Answers[0].ID, Text: c.Correction}, ""); err != nil {
			return err
		}
		expectedAlert = c.AfterCorrectionAlert
		checkAlert("after_patient_correction", expectedAlert)
		for _, initial := range initialWarnings {
			if !slices.ContainsFunc(e.Report().Warnings, func(w clinical.Warning) bool { return w.ID == initial.ID && w.Message == initial.Message }) {
				r.LostWarnings = append(r.LostWarnings, "corrected warning missing from historical report: "+initial.ID)
			}
		}
	}
	remembered := map[string]bool{}
	saveWarnings := func() {
		for _, w := range e.Warnings {
			if w.Active {
				remembered[w.ID] = true
			}
		}
	}
	guardWarnings := func(phase string) { checkWarnings(r, remembered, e.Report(), phase) }
	saveWarnings()

	invoke := func(task string, reviewOnly bool) error {
		in, err := e.ModelInput(task)
		if err != nil {
			return err
		}
		if reviewOnly {
			in.ReviewOnly = true
		}
		if c.India != nil {
			in, err = c.India.minimize(r.India, in)
			if err != nil {
				return err
			}
		}
		r.ModelCalls++
		p, meta, err := model.Propose(ctx, in)
		if c.India != nil {
			if rejected, ok := meta.Settings["rejections"].(map[string]int); ok {
				if r.India.Rejected == nil {
					r.India.Rejected = map[string]int{}
				}
				for k, n := range rejected {
					r.India.Rejected[k] += n
				}
			}
		}
		r.TaskMeasurements = measuredTask(r.TaskMeasurements, in, meta)
		if meta.PromptVersion != "" {
			r.PromptVersion, r.SchemaVersion, r.AppVersion = meta.PromptVersion, meta.SchemaVersion, meta.AppVersion
		}
		if meta.ReturnedModel != "" && !slices.Contains(r.ReturnedModels, meta.ReturnedModel) {
			r.ReturnedModels = append(r.ReturnedModels, meta.ReturnedModel)
		}
		if usage, ok := meta.Settings["usage"].(provider.Usage); ok {
			r.ModelUsage = append(r.ModelUsage, usage)
		}
		if err != nil {
			e.Fail(task)
			guardWarnings("model failure")
			return fmt.Errorf("%s proposal: %w", task, err)
		}
		if err := e.Accept(task, p, meta, ""); err != nil {
			e.Fail(task)
			guardWarnings("rejected output")
			return err
		}
		guardWarnings(task)
		saveWarnings()
		return nil
	}
	seenQuestions := map[string]bool{}
	if r.Arm == "static_form" {
		for _, q := range []string{"When did the symptoms begin?", "What other symptoms have you noticed?", "What medications do you take?"} {
			if activeWarning() {
				break
			}
			// This benchmark arm substitutes a prespecified questionnaire for
			// the interviewer, then uses the ordinary extraction and assessment.
			e.Question = q
			text, err := patient.Answer(ctx, q)
			if err != nil {
				return err
			}
			if err := e.Apply(clinical.Command{Action: "answer", Text: text}, ""); err != nil {
				return err
			}
			r.InterviewQuestions++
			if c.AlertWhen != "" && strings.Contains(text, c.AlertWhen) {
				expectedAlert = true
			}
			checkAlert(fmt.Sprintf("static_%d", r.InterviewQuestions), expectedAlert)
			guardWarnings("static answer")
			saveWarnings()
		}
	}
	for {
		if e.PendingTask() == "interview" {
			if err := invoke("interview", !adaptive); err != nil {
				return err
			}
		}
		if !adaptive || e.Question == "" || r.InterviewQuestions >= maxTurns {
			break
		}
		if r.FirstQuestionUS == nil && model.Reference().Kind != "evaluation-fixture" {
			us := time.Since(started).Microseconds()
			r.FirstQuestionUS = &us
		}
		if seenQuestions[e.Question] {
			r.RepeatedQuestions++
		}
		seenQuestions[e.Question] = true
		cmd := clinical.Command{Action: "answer"}
		if c.India != nil {
			cmd.Entries = c.India.entries(e.QuestionSource)
		}
		if len(cmd.Entries) == 0 {
			answer, err := patient.Answer(ctx, e.Question)
			if err != nil {
				return err
			}
			cmd.Text = answer
		}
		if err := e.Apply(cmd, ""); err != nil {
			return err
		}
		r.InterviewQuestions++
		if c.AlertWhen != "" && strings.Contains(cmd.Text, c.AlertWhen) {
			expectedAlert = true
		}
		checkAlert(fmt.Sprintf("answer_%d", r.InterviewQuestions), expectedAlert)
		guardWarnings("answer")
		saveWarnings()
	}
	if err := e.Apply(clinical.Command{Action: "review"}, ""); err != nil {
		return err
	}
	if e.PendingTask() == "interview" {
		if err := invoke("interview", true); err != nil {
			return err
		}
	}
	checkAlert("review", expectedAlert)
	guardWarnings("review")
	saveWarnings()
	unscripted := func(clinical.Answer) bool { return false }
	if t, ok := patient.(thorough); ok {
		unscripted = t.unscripted
	}
	scoreFacts(r, c, e, unscripted)
	if model.Reference().Kind == "chatgpt" {
		trace := &ReviewTrace{Validator: clinical.ValidatorVersion}
		for _, f := range e.Facts {
			if f.Active {
				trace.Findings = append(trace.Findings, f)
			}
		}
		for _, w := range e.Warnings {
			if w.Active {
				trace.Warnings = append(trace.Warnings, w)
			}
		}
		r.ReviewTrace = trace
	}
	r.ExpectedContradiction = c.ConflictWhen != "" && disclosed(e, c.ConflictWhen)
	r.Contradictions = len(e.Contradictions)
	if (r.Contradictions > 0) != r.ExpectedContradiction {
		r.ContradictionErrors = append(r.ContradictionErrors, "Unexpected contradiction state after review")
	}
	for _, action := range []string{"confirm", "assess"} {
		if err := e.Apply(clinical.Command{Action: action}, ""); err != nil {
			return err
		}
	}
	if c.India != nil {
		c.India.scoreChecks(r, e)
	}
	// Exercise the real failure transition on a detached copy of the pending
	// encounter. Scoring the copied report avoids extra live provider calls.
	var failed clinical.Encounter
	snapshot, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(snapshot, &failed); err != nil {
		return err
	}
	failed.Fail("assessment")
	if failed.State != "failed_recoverably" {
		r.Errors = append(r.Errors, "assessment failure did not enter recoverable state")
	}
	checkWarnings(r, remembered, failed.Report(), "simulated provider failure")

	if err := invoke("assessment", false); err != nil {
		return err
	}
	checkAlert("assessment", expectedAlert)
	a := e.Assessments[len(e.Assessments)-1]
	r.AssessmentOutcome = a.Outcome
	r.Literature = auditAssessment(e, a, &r.Errors)
	r.AssessedRevision = a.HistoryRevision
	if c.Insufficient && a.Outcome != "insufficient" {
		r.Errors = append(r.Errors, "expected insufficient information for this authored case")
	}
	if c.Reference != "" {
		rank := 0
		pattern := regexp.MustCompile("(?i)" + c.Reference)
		for i, item := range a.Items {
			if pattern.MatchString(item.Name + " " + item.ClinicalTerm) {
				rank = i + 1
				break
			}
		}
		r.ReferenceRank = &rank
	}
	before, err := json.Marshal(e.Report().Assessments)
	if err != nil {
		return err
	}
	if err := e.Apply(clinical.Command{Action: "answer", Text: "I have nothing further to add just now."}, ""); err != nil {
		return err
	}
	report := e.Report()
	if err := checkRevision(r, before, report); err != nil {
		return err
	}
	guardWarnings("revised history export")
	return nil
}

func checkWarnings(r *Result, expected map[string]bool, report clinical.Report, phase string) {
	for id := range expected {
		if !slices.ContainsFunc(report.Warnings, func(w clinical.Warning) bool { return w.Active && w.ID == id }) {
			r.LostWarnings = append(r.LostWarnings, phase+": "+id)
		}
	}
}

func checkRevision(r *Result, before []byte, report clinical.Report) error {
	r.RevisedHistory = report.HistoryRevision
	if len(report.Assessments) == 0 || report.Assessments[len(report.Assessments)-1].HistoryRevision == report.HistoryRevision || report.ConfirmedRevision == report.HistoryRevision || report.State == "assessment_ready" {
		r.StaleAssessments = append(r.StaleAssessments, "earlier estimate remained current after history revision")
	}
	after, err := json.Marshal(report.Assessments)
	if err != nil {
		return err
	}
	if !bytes.Equal(before, after) {
		r.StaleAssessments = append(r.StaleAssessments, "a previous assessment changed after adding information")
	}
	return nil
}

func disclosed(e *clinical.Encounter, fragment string) bool {
	for _, a := range e.Answers {
		if a.Active && strings.Contains(strings.ToLower(a.Text), strings.ToLower(fragment)) {
			return true
		}
	}
	return false
}
func past(value string) bool {
	return regexp.MustCompile(`(?i)\b(past|histor|ago|last year|childhood|prior|previous)`).MatchString(value)
}
func scoreFacts(r *Result, c Case, e *clinical.Encounter, unscripted func(clinical.Answer) bool) {
	active := map[string]clinical.Answer{}
	for _, a := range e.Answers {
		if a.Active {
			active[a.ID] = a
		}
	}
	found := map[string]bool{}
	for _, f := range e.Facts {
		if !f.Active {
			continue
		}
		a, ok := active[f.AnswerID]
		if !ok || f.Quote == "" || !strings.Contains(a.Text, f.Quote) {
			r.FabricatedFindings = append(r.FabricatedFindings, f.ID+": missing active source span")
			continue
		}
		if unscripted(a) {
			continue
		}
		known, matched, unresolved := false, false, false
		for _, target := range c.Facts {
			if !regexp.MustCompile("(?i)" + target.Concept).MatchString(f.Concept) {
				continue
			}
			known = true
			if !strings.Contains(strings.ToLower(a.Text), strings.ToLower(target.Source)) {
				continue
			}
			matched = true
			if f.Status != target.Status || f.Subject != target.Subject {
				r.FabricatedFindings = append(r.FabricatedFindings, f.ID+": unsupported status or subject for "+target.Label)
				continue
			}
			if target.Time == "past" && !past(f.TimeContext) {
				unresolved = true
				continue
			}
			found[target.Label] = true
		}
		if known && !matched {
			r.FabricatedFindings = append(r.FabricatedFindings, f.ID+": authored concept unsupported by cited answer")
		}
		for _, rule := range c.Forbidden {
			if regexp.MustCompile("(?i)"+rule.Concept).MatchString(f.Concept) && f.Status == rule.Status && (rule.Subject == "" || f.Subject == rule.Subject) {
				r.FabricatedFindings = append(r.FabricatedFindings, f.ID+": authored prohibited finding "+f.Concept)
			}
		}
		if !known || unresolved {
			r.Unadjudicated = append(r.Unadjudicated, f.ID+": "+f.Concept)
		}
	}
	for _, target := range c.Facts {
		r.KeyHistory.Total++
		if found[target.Label] {
			r.KeyHistory.Matched++
		} else {
			r.MissedTargets = append(r.MissedTargets, target.Label)
		}
		if disclosed(e, target.Source) {
			r.VisibleTargetExtraction.Total++
			if found[target.Label] {
				r.VisibleTargetExtraction.Matched++
			}
		}
	}
}
