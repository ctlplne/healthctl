package contract

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var personTerm = regexp.MustCompile(`(?i)\bpatients?\b`)

// Protocol names, persisted keys, and the exact tokens used by the
// historical wording reader. No exception for arbitrary report prose.
var internalWording = map[string][]string{
	"server/restore.go":         {"GET /api/clinic/patients", "DELETE /api/clinic/patients/{id}"},
	"store/rechecks.go":         {`json:"patient"`},
	"clinical/language.go":      {"patient", "patient-reported"},
	"ehr/observations.go":       {"Patient/", "patient/", "/Patient/", "Patient", "http://hl7.org/fhir/StructureDefinition/Patient"},
	"ehr/smart.go":              {"patient/Observation.rs", "context-standalone-patient", "permission-patient", "launch/patient", "launch/patient ", `json:"patient"`, "patient", "patient/Observation.s", "patient/Observation.r"},
	"interchange/abdm.go":       {"/patient", "patient", "Patient"},
	"interchange/attachment.go": {"/patient"},
	"interchange/fhir.go":       {"/patient", "Patient"},
	"interchange/vitals.go":     {"Patient"},
	"server/clinic.go":          {"patient", "patient:", "patients", "GET /api/clinic/patients", "POST /api/clinic/patients", "DELETE /api/clinic/patients/{id}", "PUT /api/clinic/patients/{id}/department"},
	"store/clinic.go":           {"healthctl/patient/%d/%s"},
}
var tableRef = regexp.MustCompile(`^(SELECT|UPDATE|INSERT|DELETE)\b(?s:.*)\b(FROM|JOIN|INTO|UPDATE) patients\b`)

func internalLiteral(path, text string) bool {
	if path == "privacy/redact.go" && strings.HasPrefix(text, `\b(?:mrn|uhid|`) {
		return true
	}
	if strings.HasPrefix(text, "(?i)") && slices.Contains([]string{"clinical/language.go", "clinical/reports.go", "clinical/context.go", "clinical/rationale.go", "privacy/redact.go", "ehr/observations.go"}, path) {
		return true
	}
	if (strings.HasPrefix(path, "server/") || strings.HasPrefix(path, "store/")) && (tableRef.MatchString(text) || strings.HasPrefix(text, "UPDATE patients SET ")) {
		return true
	}
	return slices.Contains(internalWording[path], text)
}

// Enforce authored wording without rewriting source quotations, historical
// payloads, or the protocol keys consumed by external systems.
func TestAuthoredWording(t *testing.T) {
	fset := token.NewFileSet()
	checked := 0
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		checked++
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			text, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Fatal(err)
			}
			if personTerm.MatchString(text) && !internalLiteral(strings.TrimPrefix(filepath.ToSlash(path), "../"), text) {
				t.Errorf("%s: %q", fset.Position(lit.Pos()), text)
			}
			return true
		})
		return nil
	})
	if err != nil || checked == 0 {
		t.Fatalf("no application code checked: %v", err)
	}
}
