# 0019 · Keep a focused literature question tied to its requested feature

Development decision · 21 December 2026 · EVD-01, EVD-03, EVD-04, CLN-01 and ARCH-02. Extends the consultation boundaries in [0007](0007-clinic-mode.md) and [0010](0010-workspaces.md). No new clinical content, stored fields, authorization or approval.

## Why

A topic alias can describe one feature of a passage. It does not by itself name a condition. A request about a single feature could also receive positive finding links for every other feature on the page. One quoted phrase may list alternatives that are not interchangeable. The reported sources must remain distinct.

## Decision

For the supported condition and feature questions, require the same passage to declare the condition, contain its topic alias and supply the feature through an exact quotation or approved concept. Plain topic questions keep their broader reading path. Restrict the chart comparison to the asked feature, including within a multi-concept quotation. A direct lookup on a feature-only alias cannot pull in adjacent findings. Report overlap alone cannot establish a cause, a diagnosis or absence of a condition.

Only current, confirmed self-reports from the authorized history can enter the interactive comparison. Show present, denied and uncertain observations separately with references back to the record. Suppress affirmative support for a comparison row with a denial, uncertainty or unresolved contradiction. An unmatched feature remains a gap. Do not infer normal findings. Exclude out-of-population, expired and withdrawn sources before matching. Source disagreement blocks chart support. No automatic search, model call, cached question or new export fields.

The extended comparison belongs to the interactive clinician response. No database migration is required. Preserve stored assessments, their citations and the existing standalone lookup contract. Earlier interactive results should be discarded and the search repeated after updating. Test earlier snapshots and positive and negative paths before allowing a release.
