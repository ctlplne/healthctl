package interchange

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/ctlplne/healthctl/internal/clinical"
)

// ABDMVersion is the NRCeS implementation guide the mapping was written from.
const ABDMVersion = "ndhm.in#6.5.0"

const abdmBase = "https://nrces.in/ndhm/fhir/r4/StructureDefinition/"

// ABDMSubject is what the clinic knows about the patient and the visit. The
// history itself carries none of it.
type ABDMSubject struct {
	PatientID    string // the app's own record identifier
	Name         string
	RecordNumber string // the hospital's medical record number
	ABHA         string // ABHA number or address, as staff typed it
	BirthYear    int
	Clinic       string
	VisitDay     string // YYYY-MM-DD
}

func abdm(name string) resource { return resource{"profile": []string{abdmBase + name}} }

func coded(system, code, display string) resource {
	return resource{"coding": []resource{{"system": system, "code": code, "display": display}}}
}

// A coded section of the OPConsultRecord profile. The codes are fixed by the
// profile; they name the section, not anything about the patient.
func abdmSection(code, display, title string, lines []string, entries []resource) resource {
	s := resource{"title": title, "code": coded("http://snomed.info/sct", code, display), "text": narrative(lines)}
	if len(entries) > 0 {
		s["entry"] = entries
	}
	return s
}

// These two formats carry the user's account. Selected rows are separate
// observations in FHIR and must not be flattened into this history.
func reportedHistory(f clinical.Fact) bool {
	return f.Active && !f.SourceOutdated && f.SourceType != "report_entry" && f.DocumentID == "" && f.RowID == "" && f.ReviewID == ""
}

// ABDM maps a patient-authored history to the ABDM outpatient consultation
// record: a DocumentBundle whose first entry is an OPConsultRecord Composition.
//
// The patient's words stay text. No diagnosis, drug or allergy code is
// assigned, a denied or uncertain item is never turned into a resource, and
// the only codes are the ones the profiles fix (section and document types,
// identifier types, status values). Written from the published profile pages
// of ndhm.in#6.5.0; it has not been checked against a hospital's ABDM gateway.
func ABDM(b Brief, who ABDMSubject) resource {
	key := fmt.Sprintf("abdm/%s/%d/%d/%s", b.ID, b.HistoryRevision, b.AssessmentVersion, b.UpdatedAt.UTC().Format("20060102T150405.000000000Z"))
	docID, patID, encID, deviceID, compID := uuid(key+"/document"), uuid("abdm/"+who.PatientID+"/patient"), uuid(key+"/encounter"), uuid("clinical-history/software"), uuid(key+"/composition")
	when := b.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z")
	subject := ref(patID)
	subject["display"] = who.Name

	patient := abdmPatient(b, who, patID)
	visit := resource{
		"resourceType": "Encounter", "id": encID, "meta": abdm("Encounter"),
		"text":   narrative([]string{"Outpatient visit on " + who.VisitDay + ". The user supplied this history before the consultation."}),
		"status": "planned", "class": resource{"system": "http://terminology.hl7.org/CodeSystem/v3-ActCode", "code": "AMB", "display": "ambulatory"},
		"subject": subject,
	}
	if who.VisitDay != "" {
		visit["period"] = resource{"start": who.VisitDay}
	}
	if who.Clinic != "" {
		visit["serviceProvider"] = resource{"display": who.Clinic}
	}
	software := resource{
		"resourceType": "Device", "id": deviceID,
		"text":       narrative([]string{"healthctl assembled this record from the user's answers."}),
		"deviceName": []resource{{"name": "healthctl", "type": "user-friendly-name"}},
	}
	entries := []resource{entry(patID, patient), entry(encID, visit), entry(deviceID, software)}
	add := func(id string, r resource) resource {
		entries = append(entries, entry(id, r))
		return ref(id)
	}
	unconfirmed := func(system string) resource { return coded(system, "unconfirmed", "Unconfirmed") }

	// Who wrote it: the patient, or the relative or carer who answered.
	author := subject
	if b.AnsweredBy != "" {
		id := uuid(key + "/answered-by")
		author = add(id, resource{"resourceType": "RelatedPerson", "id": id, "patient": subject,
			"text":         narrative([]string{"The person's " + b.AnsweredBy + " answered on their behalf."}),
			"relationship": []resource{{"text": b.AnsweredBy}}})
	}

	// A question about a report is not a condition. In a report visit
	// the chief complaint slice can keep the original words without a reference.
	var complaintRefs []resource
	// Preserve ambiguous first-person words as narrative. A carer's own
	// statement cannot establish an active condition for someone else.
	unclear := b.AnsweredBy != "" && clinical.CarerFirstPerson(b.Concern)
	if !b.ReportFirst && len(b.ReportFindings) == 0 && !unclear {
		complaintID := uuid(key + "/concern")
		complaint := add(complaintID, resource{
			"resourceType": "Condition", "id": complaintID, "meta": abdm("Condition"),
			"text":               narrative([]string{"Reason for the visit, in the user's words: " + b.Concern}),
			"clinicalStatus":     coded("http://terminology.hl7.org/CodeSystem/condition-clinical", "active", "Active"),
			"verificationStatus": unconfirmed("http://terminology.hl7.org/CodeSystem/condition-ver-status"),
			"code":               resource{"text": b.Concern}, "subject": subject, "recordedDate": when,
		})

		complaintRefs = append(complaintRefs, complaint)
	}
	var history, medicines, allergies, family []string
	var medicineRefs, allergyRefs, familyRefs []resource
	for _, f := range b.Facts {
		if !reportedHistory(f) {
			continue
		}
		line := fmt.Sprintf("%s · %s · %s — %s", f.Concept, strings.ReplaceAll(f.Status, "_", " "), f.Subject, f.Quote)
		if f.TimeContext != "" {
			line += " · " + f.TimeContext
		}
		present := f.Status == "reported_present"
		note := []resource{{"text": "User-reported, not verified. In their words: " + f.Quote}}
		if f.Medicine != nil && !f.SourceOutdated {
			note = append(note, resource{"text": f.Medicine.Description})
			line += " · " + f.Medicine.Description
		}
		switch {
		case f.Subject == "family":
			family = append(family, line)
			if present {
				id := uuid(key + "/family/" + f.ID)
				familyRefs = append(familyRefs, add(id, resource{
					"resourceType": "FamilyMemberHistory", "id": id, "meta": abdm("FamilyMemberHistory"),
					"text":   narrative([]string{line}),
					"status": "partial", "patient": subject,
					"relationship": resource{"text": "A relative; the relationship is in the user's words in the note"},
					"condition":    []resource{{"code": resource{"text": f.Concept}, "note": note}},
				}))
			}
		case f.Subject != "self":
			history = append(history, "About someone else: "+line)
		case f.Category == "medication":
			medicines = append(medicines, line)
			if present {
				id := uuid(key + "/medicine/" + f.ID)
				medicineRefs = append(medicineRefs, add(id, resource{
					"resourceType": "MedicationStatement", "id": id, "meta": abdm("MedicationStatement"),
					"text":   narrative([]string{line}),
					"status": "unknown", "medicationCodeableConcept": resource{"text": f.Concept},
					"subject": subject, "informationSource": author, "note": note,
				}))
			}
		case f.Category == "allergy":
			allergies = append(allergies, line)
			if present {
				id := uuid(key + "/allergy/" + f.ID)
				allergyRefs = append(allergyRefs, add(id, resource{
					"resourceType": "AllergyIntolerance", "id": id, "meta": abdm("AllergyIntolerance"),
					"text":               narrative([]string{line}),
					"clinicalStatus":     coded("http://terminology.hl7.org/CodeSystem/allergyintolerance-clinical", "active", "Active"),
					"verificationStatus": unconfirmed("http://terminology.hl7.org/CodeSystem/allergyintolerance-verification"),
					"code":               resource{"text": f.Concept}, "patient": subject, "note": note,
				}))
			}
		default:
			history = append(history, line)
		}
	}

	sections := []resource{abdmSection("422843007", "Chief complaint section", "Reason for the visit, in the user's words",
		[]string{b.Concern, fmt.Sprintf("Age %d at intake. History revision %d, confirmed by the user: %t.", b.Age, b.HistoryRevision, b.Confirmed)}, complaintRefs)}
	if len(allergies) > 0 {
		sections = append(sections, abdmSection("722446000", "Allergy record", "Allergies the user reported", allergies, allergyRefs))
	}
	if len(history) > 0 {
		sections = append(sections, abdmSection("371529009", "History and physical report", "History the user reported", history, nil))
	}
	if len(family) > 0 {
		sections = append(sections, abdmSection("422432008", "Family history section", "Family history the user reported", family, familyRefs))
	}
	if len(medicines) > 0 {
		sections = append(sections, abdmSection("721912009", "Medication summary document", "Medicines the user reported", medicines, medicineRefs))
	}
	// Everything below has no slice in the profile and is carried as text.
	var lines []string
	for _, w := range b.Warnings {
		lines = append(lines, warningLine(w, " — "))
	}
	if len(lines) > 0 {
		sections = append(sections, section("Warnings and language notices", lines))
	}
	if b.AnsweredBy != "" {
		sections = append(sections, section("Who answered", []string{"The person's " + b.AnsweredBy + " supplied these answers on their behalf. Findings reflect that account."}))
	}
	lines = append([]string{}, b.Outstanding...)
	for _, c := range b.Contradictions {
		lines = append(lines, "Unresolved discrepancy: "+c.Concept)
	}
	if len(lines) > 0 {
		sections = append(sections, section("Open questions", lines))
	}
	if c := b.Completeness; c != nil && c.Expected > 0 {
		sections = append(sections, section("History completeness (counted by the app, not a quality measure)", append([]string{c.Summary}, openItems(c)...)))
	}
	if b.Assessment != nil {
		lines = []string{fmt.Sprintf("Software-generated from user-reported history. Not verified. Not a diagnosis. Listed alphabetically, not by likelihood. Model %s / %s. %s", b.Assessment.Provider.Provider, b.Assessment.Provider.RequestedModel, b.Assessment.Outcome)}
		var topics []string
		for _, item := range b.Assessment.Items {
			topics = append(topics, item.Name+" — "+item.Explanation)
		}
		sort.Strings(topics)
		sections = append(sections, section("Topics the person may raise (software-generated, not verified)", append(lines, topics...)))
	}
	losses := []string{
		"User-reported and not verified by a clinician. " + b.PreviewNotice,
		"The user's words are text. No SNOMED CT, ICD-10 or medicine code is assigned. Items the user denied or was unsure of appear in the section text only and are not resources.",
		"Mapped to the ABDM outpatient consultation record profiles of " + ABDMVersion + ". Source files, report rows, superseded findings, corrections and the full transcript stay in the clinic's installation.",
		b.Notice, b.ModelGuidance,
	}
	title := "User-reported history before the visit"
	if b.Demo {
		title = "FICTIONAL EXERCISE - " + title
	}
	if b.ScopeReason != "" {
		losses = append(losses, "Scope limitation "+b.ScopeReason)
	}
	if b.ReviewStatus != "" {
		losses = append(losses, "Review status "+b.ReviewStatus)
	}
	sections = append(sections, section("How to read this record", losses))

	composition := resource{
		"resourceType": "Composition", "id": compID, "meta": abdm("OPConsultRecord"),
		"text":   narrative([]string{title, b.Concern, "User-reported history written before the consultation. Not verified. Not a diagnosis."}),
		"status": "preliminary", "type": withText(coded("http://snomed.info/sct", "371530004", "Clinical consultation report"), "User-reported history before an outpatient consultation"),
		"subject": subject, "encounter": ref(encID), "date": when,
		"author": []resource{author, ref(deviceID)}, "title": title, "section": sections,
	}
	if who.Clinic != "" {
		composition["custodian"] = resource{"display": who.Clinic}
	}
	bundle := resource{
		"resourceType": "Bundle", "id": docID,
		"meta": resource{"versionId": strconv.Itoa(b.HistoryRevision), "lastUpdated": when, "profile": []string{abdmBase + "DocumentBundle"},
			"security": []resource{{"system": "http://terminology.hl7.org/CodeSystem/v3-Confidentiality", "code": "V", "display": "very restricted"}}},
		"identifier": resource{"system": "urn:ietf:rfc:3986", "value": "urn:uuid:" + docID},
		"type":       "document", "timestamp": when,
		"entry": append([]resource{entry(compID, composition)}, entries...),
	}
	return bundle
}

func withText(c resource, text string) resource {
	c["text"] = text
	return c
}

// External display terms are verbatim protocol data. Keep them inside
// Coding, distinct from the application's own CodeableConcept.text.
//
//go:embed hl7-v2-0203.json
var identifierTerms []byte

var identifierTypes = func() map[string]string {
	var terms struct {
		URL, Version string
		Display      map[string]string
	}
	if json.Unmarshal(identifierTerms, &terms) != nil ||
		terms.URL != "http://terminology.hl7.org/CodeSystem/v2-0203" || terms.Version != "4.0.0" ||
		len(terms.Display) != 2 || terms.Display["PI"] == "" || terms.Display["MR"] == "" {
		panic("invalid embedded HL7 identifier terminology")
	}
	return terms.Display
}()

func abdmPatient(b Brief, who ABDMSubject, patID string) resource {
	var identifiers []resource
	if who.RecordNumber != "" {
		identifiers = append(identifiers, resource{"type": withText(coded("http://terminology.hl7.org/CodeSystem/v2-0203", "MR", identifierTypes["MR"]), "Medical record number"), "value": who.RecordNumber})
	}
	if who.ABHA != "" {
		identifiers = append(identifiers, resource{"type": withText(coded("https://nrces.in/ndhm/fhir/r4/CodeSystem/ndhm-identifier-type-code", "ABHA", "Ayushman Bharat Health Account (ABHA) ID"), "ABHA, as typed at registration and not verified with ABDM"), "value": who.ABHA})
	}
	// The profile requires an identifier. With neither of the above, the app's
	// own record identifier stands in, labelled as local.
	if len(identifiers) == 0 {
		local := withText(coded("http://terminology.hl7.org/CodeSystem/v2-0203", "PI", identifierTypes["PI"]),
			"healthctl clinic record identifier (local to this installation)")
		identifiers = append(identifiers, resource{"type": local, "value": who.PatientID})
	}
	patient := resource{
		"resourceType": "Patient", "id": patID, "meta": abdm("Patient"),
		"text":       narrative([]string{who.Name + ", as registered at the front desk. Age " + strconv.Itoa(b.Age) + " as given at intake."}),
		"identifier": identifiers, "name": []resource{{"text": who.Name}},
	}
	if who.BirthYear != 0 {
		patient["birthDate"] = strconv.Itoa(who.BirthYear)
	}
	return patient
}
