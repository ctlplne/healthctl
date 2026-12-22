package clinical

// ApplyInterviewRestrictions applies the running installation's restrictions
// after decryption, including when loading work for a background worker. No
// release has approved either specialist path. Preserve the settings at
// intake for audit, including when an adult corrects the intake later.
func (e *Encounter) ApplyInterviewRestrictions() {
	e.restrictSpecialist = true
	if e.Age >= 18 && !e.PregnancyRelated {
		return
	}
	// An existing history-only record already has its original limitation.
	if e.ScopeReason == "" {
		e.setScope()
	}
	if e.Question != "" {
		if !contains(e.Outstanding, e.Question) {
			e.Outstanding = append(e.Outstanding, e.Question)
		}
		for _, id := range e.QuestionReviewIDs {
			if !contains(e.OutstandingReviewIDs, id) {
				e.OutstandingReviewIDs = append(e.OutstandingReviewIDs, id)
			}
		}
	}
	for i := range e.PrivateChecks {
		e.PrivateChecks[i].Stale = true
	}
	e.State = StateUnsupported
	e.Pending, e.FailedTask, e.Question = "", "", ""
	e.ReviewExtraction = false
	e.QuestionSource, e.QuestionReviewIDs = nil, nil
	e.Choices = []string{}
	e.Pathways, e.RedFlagsDue, e.Gaps, e.Completeness = nil, nil, nil, nil
}
