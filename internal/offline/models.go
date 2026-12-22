package offline

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

// This inventory never downloads files, invokes a runtime or enables a
// capability. Each variant has its own reviewed, site-signed manifest.
// The release revision pins the healthctl source and the sidecar pins
// the exact comparison configuration, including deployment resources.
type ComparisonPlan struct {
	BaselineSHA256 string `json:"baselineSHA256"`
	LoopbackPort   int    `json:"loopbackPort"`

	ServedModel    string `json:"servedModel"`
	Format         string `json:"format"`
	Variant        string `json:"variant"`
	WeightSource   string `json:"weightSource"`
	WeightRevision string `json:"weightRevision"`
	Runtime        string `json:"runtime"`
	RuntimeSHA256  string `json:"runtimeSHA256"`
	TemplateSHA256 string `json:"templateSHA256"`
	Precision      string `json:"precision"`
	Quantization   string `json:"quantization"`
	ContextTokens  int    `json:"contextTokens"`
	Concurrency    int    `json:"concurrency"`
	Hardware       string `json:"hardware"`
	MemoryMiB      int    `json:"memoryMiB"`
	CorpusSHA256   string `json:"corpusSHA256"`
	ApprovalRecord string `json:"approvalRecord"`
}

func validatePlan(dir *os.Root, m Manifest, out *ComparisonPlan) error {
	var planFile *Component
	hasWeights := false
	for i, part := range m.Files {
		switch filepath.Ext(part.Name) {
		case ".gguf", ".safetensors":
			hasWeights = true
		case ".json", ".txt", ".jinja", ".model":
			if part.Name == "qualification.json" {
				planFile = &m.Files[i]
			}
		default:
			return invalid
		}
	}
	if planFile == nil || !hasWeights {
		return invalid
	}
	raw, err := read(dir, planFile.Name, 32768)
	digest := sha256.Sum256(raw)
	if err != nil || int64(len(raw)) != planFile.Bytes || hex.EncodeToString(digest[:]) != planFile.SHA256 {
		return invalid
	}
	var p ComparisonPlan
	if json.Unmarshal(raw, &p) != nil {
		return invalid
	}
	canonical, err := json.Marshal(p)
	if err != nil || !bytes.Equal(canonical, raw) || !hash.MatchString(p.BaselineSHA256) || p.LoopbackPort < 1024 || p.LoopbackPort > 65535 || p.Format != "healthctl/qualification-1" || p.Variant != m.Channel || !filename.MatchString(p.ServedModel) ||
		!hash.MatchString(p.RuntimeSHA256) || !hash.MatchString(p.TemplateSHA256) || !hash.MatchString(p.CorpusSHA256) ||
		p.ContextTokens <= 0 || p.Concurrency <= 0 || p.MemoryMiB <= 0 || !filename.MatchString(p.ApprovalRecord) {
		return invalid
	}
	origin, err := url.Parse(p.WeightSource)
	if err != nil || len(p.WeightSource) > 1024 || origin.Scheme != "https" || origin.Hostname() == "" || origin.User != nil || origin.RawQuery != "" || origin.Fragment != "" {
		return invalid
	}
	for _, field := range []string{p.WeightRevision, p.Runtime, p.Precision, p.Quantization, p.Hardware} {
		if strings.TrimSpace(field) == "" || len(field) > 240 || strings.IndexFunc(field, unicode.IsControl) >= 0 {
			return invalid
		}
	}
	if out != nil {
		*out = p
	}
	return nil
}

func inventoryFile(dir *os.Root, part Component) error {
	info, err := dir.Lstat(part.Name)
	if err != nil || !info.Mode().IsRegular() || info.Size() != part.Bytes {
		return invalid
	}
	f, err := dir.Open(part.Name)
	if err != nil {
		return invalid
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, part.Bytes+1))
	if err != nil || n != part.Bytes || hex.EncodeToString(h.Sum(nil)) != part.SHA256 {
		return invalid
	}
	return nil
}

func ModelInventory(action, src, root, key, variant, platform, pin string, after int64, now time.Time) error {
	if (variant != "medgemma-2-e4b" && variant != "medgemma-2-26b-a4b") || !hash.MatchString(pin) || !filepath.IsAbs(root) {
		return invalid
	}
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() {
		return invalid
	}
	name := variant + "-" + pin
	installed := filepath.Join(root, name)
	switch action {
	case "import":
		if src == "" || after < 0 {
			return invalid
		}
	case "verify", "remove":
		if src != "" || after != -1 {
			return invalid
		}
		info, err = os.Lstat(installed)
		if err != nil || !info.IsDir() {
			return invalid
		}
		src = installed
		after = 0
	default:
		return invalid
	}
	dir, err := os.OpenRoot(src)
	if err != nil {
		return invalid
	}
	defer dir.Close()
	m, raw, _, err := inspect(dir, key, variant, platform, after, now, action == "remove")
	sum := sha256.Sum256(raw)
	if err != nil || hex.EncodeToString(sum[:]) != pin || validatePlan(dir, m, nil) != nil {
		return invalid
	}
	if action == "import" {
		if _, err = os.Lstat(installed); !os.IsNotExist(err) {
			return invalid
		}
		tmp, err := os.MkdirTemp(root, ".pending-model-")
		if err != nil {
			return invalid
		}
		defer os.RemoveAll(tmp)
		candidate := filepath.Join(tmp, "verified")
		staged, err := Stage(src, candidate, key, variant, platform, after, now)
		if err != nil {
			return invalid
		}
		copied, err := json.Marshal(staged)
		if err != nil || !bytes.Equal(raw, copied) || os.Rename(candidate, installed) != nil {
			return invalid
		}
		return nil
	}
	names, err := os.ReadDir(installed)
	if err != nil || len(names) != len(m.Files)+2 {
		return invalid
	}
	for _, part := range m.Files {
		if inventoryFile(dir, part) != nil {
			return invalid
		}
	}
	if action == "remove" {
		// Only delete an exact, operator-selected installed copy. Expiry
		// disables verification but cannot prevent normal retirement.
		for _, part := range m.Files {
			if dir.Remove(part.Name) != nil {
				return invalid
			}
		}
		if dir.Remove("release.sig") != nil || dir.Remove("release.json") != nil || dir.Close() != nil || os.Remove(installed) != nil {
			return invalid
		}
	}
	return nil
}

// ComparisonSettings rechecks the signed, pinned plan without rereading
// large weights for every request. Verify the entire inventory first and
// keep it read-only until the host is stopped.
func ComparisonSettings(root, key, variant, platform, pin, source, dataset, baseline string, now time.Time) (ComparisonPlan, error) {
	var p ComparisonPlan
	if !hash.MatchString(pin) || !filepath.IsAbs(root) || (variant != "medgemma-2-e4b" && variant != "medgemma-2-26b-a4b") {
		return p, invalid
	}
	dir, err := os.OpenRoot(filepath.Join(root, variant+"-"+pin))
	if err != nil {
		return p, invalid
	}
	defer dir.Close()
	m, raw, _, err := inspect(dir, key, variant, platform, 0, now, false)
	digest := sha256.Sum256(raw)
	if err != nil || hex.EncodeToString(digest[:]) != pin || m.Revision != source || validatePlan(dir, m, &p) != nil || p.CorpusSHA256 != dataset || p.BaselineSHA256 != baseline {
		return ComparisonPlan{}, invalid
	}
	return p, nil
}
