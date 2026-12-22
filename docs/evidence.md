# Local evidence library

The installation ships 33 short educational passages from 32 agency pages. Edition 2026-12-22.1 adds respiratory, digestive, endocrine, joint, skin and urinary topics, anemia, dehydration, sleep apnea, hypertension and back pain. Try “Can asthma cause wheezing?” or “Can anaemia cause dizziness?” The answers describe what the source lists. They cannot identify a cause for a person. All entries include a publisher, dated source, original section, exact quotation, source link, publisher reuse policy, applicability limits, and verification date. The immutable source manifest is [starter.json](../internal/evidence/starter.json).

## Rights and review

The first eight entries were checked on 21 November 2026. The 25 additions were checked against the summaries on 22 December 2026. Dates in the manifest reproduce the publisher's displayed update or review date. The NIDDK source supplies a month and year only. Verification covers the attribution, passage text and published reuse terms. Independent clinical review of applying these passages in this application is pending.

| Passage sources | Material included and reuse basis |
|---|---|
| Common Cold, Hay Fever, Migraine, Urinary Tract Infections and 25 additional MedlinePlus topic summaries | Excerpts from the agency-produced health topic **summary**. Courtesy of MedlinePlus from the National Library of Medicine. MedlinePlus explicitly lists these summaries as public-domain material in the US. The external articles and licensed encyclopedia linked from each page are outside the pack. [MedlinePlus content terms](https://medlineplus.gov/about/using/usingcontent/) |
| How to Understand Your Lab Results | Agency-produced medical test article included in the same explicit public-domain categories. Courtesy of MedlinePlus from the National Library of Medicine. [Medical test information reuse terms](https://medlineplus.gov/about/using/usingcontent/) |
| Bloating and distention | Unmodified text from an NIDDK user information page, attributed to the National Institute of Diabetes and Digestive and Kidney Diseases. The source identifies the agency's health information service. The passage uses no licensed illustration or third-party article. [NIDDK copyright](https://www.niddk.nih.gov/copyright) |
| Balance Disorders | Short passage from NIDCD's own publication 00-4374, provided under the agency's public-domain policy. Images and outside linked material are excluded. [NIDCD website policy](https://www.nidcd.nih.gov/policies) |

The source terms apply separately from the software license. No agency has endorsed this application. Operators distributing content outside the US should review the applicable territorial rights.

## Retrieval and citations

The backend builds an index from the active version of each collection and caches it by immutable content hashes. Passage browsing ranks matches in titles, sections, publishers and quoted text. A phrase that appears in the body can retrieve the passage even when it is absent from topic aliases. The separate question mode accepts curated topic aliases, definitions, and specific condition-and-feature questions supported by a quoted passage. The server displays the exact passage and the limits defined by its source record. It abstains for unsupported questions such as an individual diagnosis, treatment decision, or unknown topic. Search uses POST with an authenticated session and CSRF token. It performs no network request and keeps no search transcript. Opening a publisher link is the user's separate browser action.

The differential stores a passage snapshot, its item index and corpus version, or an explicit unavailable result. A topic-only match is labeled related reading. A supported feature link requires a named condition, a curated concept whose quotation occurs in the source, and an active, confirmed, self-reported positive finding cited by the estimate. The link carries the exact source words, immutable passage reference and matched fact IDs. The passage must also declare general-education applicability and an age interval that includes the user. An ambiguous population, denied symptom, family history, past-only finding, or report measurement cannot create one of these symptom links. It cannot establish that this person has that condition. During later reads the backend adds the cited version's current lifecycle status. A withdrawn version stays legible on prior results. New searches use active versions only. A failed library lookup leaves the estimate available with a message explaining the missing evidence.

Conflicts are declared by a pack author with full immutable passage references. When either side of a declared relationship matches, the search returns both active passages and identifies the declared disagreement. It also signals an unavailable counter-source. The system does not infer consensus from an empty conflict list. The bundled educational definitions contain no declared disagreements.

## Installing local content

The authenticated owner can import a small JSON collection from evidence settings. The pack uses the format in [starter.json](../internal/evidence/starter.json). Give an operator collection its own ID, version and title. Each entry needs a stable ID, source page and section, a quotation of up to 1,000 bytes, one or more focused topic aliases, publisher, publication/update date, verification date, population, limitations, rights text and rights URL. Explicitly confirm that your installation can store, display, and include excerpts in user-directed reports under the relevant terms. Operators must verify rights and clinical applicability for their material.

Use lower-case letters, numbers, dots and hyphens for collection, version and passage IDs. Set `applicability.scope` to `manual_review` for restricted or uncertain populations. For broadly applicable educational sources, an explicitly declared `general_education` scope and supported `minAge` and `maxAge` enable age matching. Optional `conditions` and `features` restrict links to named conditions and an exact supporting quotation with its verified concept aliases. Operators must verify the meaning, target population, and limits for each linked feature. For an author's declared conflict, add `collection/version/passage` to `conflictsWith`. Set `reviewStatus` to `unreviewed_for_application` unless a specific review is documented. The alternative `operator_attested` requires a `reviewRecord` explaining who reviewed what and when. Operator-supplied review information has no independent verification by the software. No version can mark a user's AI estimate as reviewed.

The owner can install a newer version, withdraw a version with a reason, or reactivate a previously stored version to roll back. Installing a new version atomically retires its predecessor. A previously installed version cannot be overwritten. The operation records its version and reason in the local database's lifecycle history. Rollback reuses the exact stored content. The database backup covers the library, its lifecycle history and operator-attested records. Limits are 48 KiB per request, up to 100 entries per pack and 128 collection versions per installation.

## Managed collections in the 1.0 development branch

Migration 018 adds quarantine. In **Model settings**, open **Evidence collections and rights**. Include a top-level access object like this in the existing manifest.

```json
{"access":{"kind":"institutional","audience":"clinic","jurisdiction":"IN","attribution":"Fictional training exercise","index":true,"display":true,"model":false,"redistribute":false,"until":"2027-03-01"}}
```

Use a dated authorization record and terms verified for each source. Supported kinds are public, licensed and institutional. An institutional scope requires clinic access. Personal and clinic libraries are separate. Index and local display permission are both required. The first day without access is the specified UTC date. Review the staged text and record the decision against the displayed SHA-256. For a replacement, set `supersedes` to the currently active version within the access object. The previous version remains available until the new one is activated. Reactivate a retained, licensed version for rollback. Withdrawal ends managed access. Supply a newly reviewed version for reuse.

The compatibility API for older manifests still accepts an explicit local rights confirmation. It treats that authorization as local to the owner. Managed imports are for interactive lookup only. They never enter stored assessments, downloads or model calls even if broader rights are recorded. Documents already exported elsewhere cannot be recalled. A reference shown earlier can remain on an open screen until refreshed. Reopen it to verify status. Close open sessions when permissions change.

Browse ranks title, section, text and publisher occurrences with respective weights 5, 3, 2 and 1, plus 10 per matched query term, 50 for the whole phrase and the curated alias bonuses described below. Question mode uses narrow aliases and approved verbatim features. A link with no passage supplies no evidence. Search traces describe local matching and limitations.

## Indian publisher links · development review · 2026-12-21

The [in-guidance directory](../internal/clinical/content/in-guidance.json) contains seven links. It uses a separate `links` array in a pack with no passages. A link has a fixed publisher, title, HTTPS address, verification date and application checklist IDs. The embedded directory is validated against those ID and host lists. There is no remote search, text ingestion, quoted claim, model access or automatic retrieval. The contents require site and clinical review. Uploaded passage packs cannot mix in external links of this kind.

In a signed-in personal or assigned clinician brief, expand **Guidance for this concern · India**. The subject is a broad checklist. A reference cannot support a finding about this person. Opening an external site can reveal the chosen topic and IP address. Links open without an HTTP referrer and never include user text. In a disconnected deployment keep using the local library. Visit invitation holders, external brief readers, machine exports and printouts do not receive the directory.

- Confirmed five linked documents via the [ICMR standard treatment workflow index](https://www.icmr.gov.in/standard-treatment-workflows-stws). The paediatric pointer belongs only to the child fever checklist. The two urinary entries concern different topics.
- The fever pointer goes to the [NCDC programme directory](https://ncdc.mohfw.gov.in/includes/About/CentresAndDivision/BacterialDisease.php). The direct antimicrobial and sepsis PDF was not independently accessible at the check. Reverify it before adding a direct target.
- The respiratory pointer uses the [Central TB Division guidelines directory](https://tbcindia.mohfw.gov.in/guidelines/). It does not classify respiratory symptoms as tuberculosis.
- The current national essential medicines document could not be verified from the publisher. Keep that entry pending. Do not substitute an old list. The clinical lead and counsel must review the mapping and [reuse questions](legal-brief-india.md).

## Comparing active editions

In a managed pack, `access.reviewUntil` optionally names the first UTC date requiring a new review, in YYYY-MM-DD form. Set it independently of the end of rights in `until`. The earlier cutoff stops new searches and direct opens even on an offline installation. Keep the clock accurate. A stored active state can outlive a review. Look for **Collection unavailable** in the management view. Retain earlier history, withdraw the version and submit a new reviewed edition. Without a review deadline there is no automatic review expiry. The license cutoff still applies.

For **Browse passages**, the [search trace](v1/screens/retrieval.png) shows how the active sources were ranked. A local phrase index maps curated topic and feature aliases to each source separately. It matches whole tokens, counts a distinct term once, and adds 30 points for either class or 60 points for both in the same passage when aliases cover at least half of the distinct non-stop terms. The final candidate must match at least half of the terms. The lexical field weights and phrase bonus above apply independently. No language model or external search is involved. Local embedding inference is unqualified. A browsing hit cannot answer a question by itself.

For a question attached to a confirmed chart, the current history revision and allowed population are checked before matching. Only current self-reported positive findings from confirmed answers can support an exact passage link. A declared disagreement suppresses support, even when an opposing record is unavailable. Compare the two records where both are permitted. Historical links remain visible with their availability and changes flagged. Source excerpts remain separate from the person's reported words. Support here means an exact curated feature and attribution check. Clinical applicability and agreement with the source author require independent review.

Run `go run ./cmd/evidence-check` for current coverage and results. Keep the [earlier coverage report](v1/literature-01.json) for comparison. It exercises the bundled catalog only. Times include lookup and link checking, excluding indexing, network and UI. Missing topics, region, population and age limits remain visible. No clinical grades, independent adjudication, publication rights or delivery guarantees follow from those scores.
## Recheck an interactive search

The active collection is checked again when a search returns and when you inspect a citation. An attached question also requires the same confirmed visit. The second request sends no search words. A different collection, expired rights or unavailable citation clears the interactive result. A delayed reply cannot replace a newer search mode.

Read the **Access checked** time. Results are snapshots. Search again before relying on one, especially after editing a visit or learning that a source changed. Results disappear after five minutes or at an earlier license or review deadline. There is no background renewal or continuous notification of changes. A change on another device can occur during this interval. Historical citations in saved reports follow the separate retention and withdrawal rules above.

## Research on a visit

Open a confirmed fictional visit assigned to you. In **Clinical workspace** check the revision and age just above **Question about this history**. The local library uses the age at intake and can match only eligible, confirmed self-reports. No model receives the history during this lookup. Use **Standalone evidence search** on the clinic home screen to search without a visit. A passage match describes overlap only. Inspect each source and any disagreement.

Eligibility is applied before ranking for manual chart search and newly attached topic reading. The code checks both names of a proposed topic in the same filtered collection. An unsupported population or unknown age cannot supply a new chart citation. A general search can still return background reading.

Earlier assessments remain separate. An older citation is checked against the age saved with its confirmed history. The original assessment stays visible if a later intake changes. Uncertain applicability, expired review and changed editions cannot supply current support. For a beta 7 snapshot with no collection hash, the reader requires an exact match of all saved fields against an active, unrestricted edition with a known hash. It uses the hash only for that check. **View saved excerpt** reads the original text from the record. Search again for current reading. If a direct read fails or shows different content, reopen the history and check the active edition. A later response cannot replace a newer selection.
See the [phone](v1/screens/research-scope-mobile.png) and [desktop](v1/screens/research-scope-desktop.png) search disclosure before submission.

### Compare a passage with this visit

Try **Can hay fever cause sneezing?** on the fictional visit with a runny nose and sneezing. In **Compare with this history**, find the excerpt and choose **Read answer** to see the original wording. Only the sneezing report should appear for that question. Try **hay fever** to compare other features. See the [desktop example](v1/screens/research-comparison.png) or the [phone example](v1/screens/research-comparison-mobile.png).

The search looks for an explicitly listed condition and feature in the same active passage. An association cannot establish causation or a diagnosis. Denials, uncertainty and conflicting accounts appear separately and cannot support a positive match on that row. A missing statement leaves a gap. Caregiver reports, changed answers and statements without a verified original quotation are excluded from this comparison. The comparison disappears with the interactive search. The saved visit does not change.

Discard earlier results and search again after updating. Earlier versions could link unrelated findings from the same passage. Run `go run ./cmd/evidence-check` to exercise the 26 original cases, 33 additional cases and eight focused questions separately. The examples test software behavior with the starter collection. Independent review remains open.
