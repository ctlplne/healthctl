package interchange

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/encoding/charmap"
)

// healthPDF emits only fixed PDF operators. All text operands are hex strings.
// Stop if the built-in font cannot represent any part of a warning or history.
func healthPDF(title string, lines []string) ([]byte, error) {
	var text []string
	for _, v := range lines {
		for _, line := range strings.Split(strings.ReplaceAll(v, "\r\n", "\n"), "\n") {
			line = strings.ReplaceAll(line, "\t", "    ")
			if strings.IndexFunc(line, unicode.IsControl) >= 0 {
				return nil, errors.New("control character in document")
			}
			encoded, err := charmap.Windows1252.NewEncoder().String(line)
			if err != nil {
				return nil, err
			}
			for len(encoded) > 80 {
				at := strings.LastIndexByte(encoded[:80], ' ')
				if at < 1 {
					at = 80
				}
				text = append(text, encoded[:at])
				encoded = strings.TrimPrefix(encoded[at:], " ")
			}
			text = append(text, encoded)
			if len(text) > 5000 {
				return nil, errors.New("attachment too long")
			}
		}
	}
	const perPage = 49
	count := (len(text) + perPage - 1) / perPage
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", "", "<< /Type /Font /Subtype /Type1 /BaseFont /Courier /Encoding /WinAnsiEncoding >>"}
	var children []string
	for i := range count {
		var stream strings.Builder
		stream.WriteString("BT /F 10 Tf 50 792 Td 14 TL\n")
		write := func(s string) { fmt.Fprintf(&stream, "<%s> Tj T*\n", hex.EncodeToString([]byte(s))) }
		write(title)
		write("--------------------------------------------------------------------------------")
		for _, line := range text[i*perPage : min(len(text), (i+1)*perPage)] {
			write(line)
		}
		stream.WriteString("ET\nBT /F 9 Tf 50 40 Td\n")
		write(fmt.Sprintf("healthctl   /   Confidential   /   Page %d of %d", i+1, count))
		stream.WriteString("ET\n")
		page := len(objects) + 1
		children = append(children, fmt.Sprintf("%d 0 R", page))
		objects = append(objects, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F 3 0 R >> >> /Contents %d 0 R >>", page+1), fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", stream.Len(), stream.String()))
	}
	objects[1] = fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(children, " "), count)
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	var offsets []int
	for n, o := range objects {
		offsets = append(offsets, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", n+1, o)
	}
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return buf.Bytes(), nil
}

// HealthDocument maps a generated preliminary history to the 6.5.0
// HealthDocumentRecord structure. No claim of profile or gateway acceptance.
func HealthDocument(b Brief, who ABDMSubject) (resource, error) {
	if !b.Confirmed || b.HistoryRevision < 1 {
		return nil, errors.New("confirm current history before export")
	}
	title := "Experimental history - preliminary, unverified"
	if b.Demo {
		title = "FICTIONAL EXERCISE - " + title
	}
	losses := []string{
		title + ". PDF snapshot of a user-reported history, not a signed clinical report.",
		"Any ABHA was entered at registration and remains unverified.",
		"No coded findings or automatic interpretation. No transcript, original reports, report rows, private checks, lab feed, readings, model topics, drafts or correction log.",
		"Check the latest visit for changes. This file has no individual profile check or gateway approval.",
	}
	lines := []string{b.PreviewNotice, b.Notice, b.ModelGuidance, "", who.Name, fmt.Sprintf("Visit %s    Age %d    Confirmed history %d", who.VisitDay, b.Age, b.HistoryRevision), "Review status " + b.ReviewStatus}
	if b.AnsweredBy != "" {
		lines = append(lines, "Answered by the person's "+b.AnsweredBy)
	}
	if b.ScopeReason != "" {
		lines = append(lines, "Scope limitation   "+b.ScopeReason)
	}
	lines = append(lines, "", "Warnings and language notices shown by the app")
	for _, w := range b.Warnings {
		line := warningLine(w, " - ")
		lines = append(lines, line)
		losses = append(losses, line)
	}
	if len(b.Warnings) == 0 {
		lines = append(lines, "No recorded warning. This does not establish safety.")
	}
	lines = append(lines, "", "Reported concern", b.Concern, "", "Reported findings - unverified")
	for _, f := range b.Facts {
		if reportedHistory(f) {
			lines = append(lines, fmt.Sprintf("[%s / %s] %s - %s", f.Subject, f.Status, f.Concept, f.Quote))
		}
	}
	lines = append(lines, "", "Unresolved questions and discrepancies")
	lines = append(lines, b.Outstanding...)
	for _, c := range b.Contradictions {
		lines = append(lines, "Check "+c.Concept)
	}
	lines = append(lines, "", "Coverage and omissions")
	lines = append(lines, losses[:4]...)
	pdf, err := healthPDF(title, lines)
	if err != nil {
		return nil, err
	}
	key := uuid(fmt.Sprintf("health-doc-1/%s/%d/%s/%x", b.ID, b.HistoryRevision, b.UpdatedAt.UTC().Format(time.RFC3339Nano), sha256.Sum256(pdf)))
	patID := uuid("abdm/" + who.PatientID + "/patient")
	subject := ref(patID)
	compID, refID, deviceID := uuid(key+"/composition"), uuid(key+"/pdf"), uuid("clinical-history/software")
	when := b.UpdatedAt.UTC().Format(time.RFC3339)
	kind := coded("http://snomed.info/sct", "419891008", "Record artifact")
	author := []resource{ref(deviceID)}
	note := append([]string{b.PreviewNotice, b.Notice, b.ModelGuidance}, losses...)
	section := resource{"title": "History attachment and mapping limits", "code": kind, "text": narrative(note), "entry": []resource{ref(refID)}}
	comp := resource{"resourceType": "Composition", "id": compID, "meta": abdm("HealthDocumentRecord"), "status": "preliminary", "type": kind, "subject": subject, "date": when, "author": author, "title": title, "section": []resource{section}, "text": narrative(note)}
	attachment := resource{"contentType": "application/pdf", "data": base64.StdEncoding.EncodeToString(pdf), "title": title, "size": len(pdf), "creation": when}
	doc := resource{"resourceType": "DocumentReference", "id": refID, "meta": abdm("DocumentReference"), "status": "current", "docStatus": "preliminary", "type": kind, "subject": subject, "date": when, "author": author, "description": title, "content": []resource{{"attachment": attachment}}, "text": narrative(note)}
	device := resource{"resourceType": "Device", "id": deviceID, "deviceName": []resource{{"name": "healthctl", "type": "user-friendly-name"}}, "text": narrative([]string{"healthctl generated the preliminary history."})}
	return resource{"resourceType": "Bundle", "id": key, "identifier": resource{"system": "urn:ietf:rfc:3986", "value": "urn:uuid:" + key}, "meta": resource{"profile": []string{abdmBase + "DocumentBundle"}, "lastUpdated": when, "versionId": fmt.Sprint(b.HistoryRevision), "security": []resource{{"system": "http://terminology.hl7.org/CodeSystem/v3-Confidentiality", "code": "V"}}}, "type": "document", "timestamp": when, "entry": []resource{entry(compID, comp), entry(patID, abdmPatient(b, who, patID)), entry(deviceID, device), entry(refID, doc)}}, nil
}
