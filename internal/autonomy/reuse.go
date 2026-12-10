package autonomy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type ReuseRequest struct {
	Basis ReuseBasis `json:"basis"`
	Prior *SavedRun  `json:"prior,omitempty" jsonschema:"Existing checkpoint for comparison; omit to fingerprint the current basis"`
}

type ReuseBasis struct {
	InputProjectPath          string   `json:"input_project_path" jsonschema:"Absolute path to the exact saved source EVO used for this design basis; its bytes are hashed"`
	VendorBuild               string   `json:"vendor_build" jsonschema:"Exact DIALux build observed by a contract verification"`
	ToolContractSHA256        string   `json:"tool_contract_sha256" jsonschema:"Reviewed tool contract SHA-256 observed on this runtime"`
	Mode                      string   `json:"mode" jsonschema:"full_project or room_independent"`
	InterreflectionRequired   *bool    `json:"interreflection_required" jsonschema:"Explicit decision whether cross-room light exchange matters"`
	RoomIDs                   []string `json:"room_ids" jsonschema:"Exact audited room scope using stable identifiers"`
	SceneIDs                  []string `json:"scene_ids" jsonschema:"Exact audited scene scope using stable identifiers"`
	SurfaceIDs                []string `json:"surface_ids" jsonschema:"Exact audited surfaces using unique stable or qualified identifiers"`
	LightingInputsSHA256      string   `json:"lighting_inputs_sha256" jsonschema:"Digest of the reviewed manifest covering geometry, materials, maintenance and exact photometry, placement and control assignments"`
	CalculationSettingsSHA256 string   `json:"calculation_settings_sha256" jsonschema:"Digest of the exact calculation settings and domain"`
	CriteriaSHA256            string   `json:"criteria_sha256" jsonschema:"Digest of the approved criteria, applicability and comparison basis"`
}

type SavedRun struct {
	BasisSHA256      string `json:"basis_sha256"`
	Completed        bool   `json:"completed" jsonschema:"Native completion independently observed for this exact scope"`
	CoverageVerified bool   `json:"coverage_verified" jsonschema:"All required surfaces and scope independently reviewed"`
	QAStatus         string `json:"qa_status" jsonschema:"Scoped QA outcome: pass, fail or inconclusive"`
	ResultPath       string `json:"result_path" jsonschema:"Absolute path to the saved result EVO to verify"`
	ResultSHA256     string `json:"result_sha256"`
	QAPath           string `json:"qa_path" jsonschema:"Absolute path to the reviewed QA JSON record. Requires a matching calculation_basis_sha256, runtime, scope and result digest"`
	QASHA256         string `json:"qa_sha256"`
}

type ReuseDecision struct {
	Status             string   `json:"status" jsonschema:"fingerprinted, recalculate or reusable"`
	BasisSHA256        string   `json:"basis_sha256"`
	InputProjectSHA256 string   `json:"input_project_sha256"`
	Reasons            []string `json:"reasons"`
	EvidenceBoundary   string   `json:"evidence_boundary"`
}

// CheckReuse checks byte identity and the declared engineering scope without opening DIALux.
func CheckReuse(ctx context.Context, in ReuseRequest) (ReuseDecision, error) {
	canonical, err := canonicalReuseBasis(in.Basis)
	if err != nil {
		return ReuseDecision{}, err
	}
	f, err := openEvidence(canonical.InputProjectPath, ".evo")
	if err != nil {
		return ReuseDecision{}, fmt.Errorf("input_project_path: %w", err)
	}
	projectSHA, err := evidenceSHA(ctx, f)
	f.Close()
	if err != nil {
		return ReuseDecision{}, fmt.Errorf("input_project_path: %w", err)
	}
	canonical.InputProjectPath = ""
	key, err := json.Marshal(struct {
		Version  int        `json:"version"`
		InputSHA string     `json:"input_sha256"`
		Basis    ReuseBasis `json:"basis"`
	}{1, projectSHA, canonical})
	if err != nil {
		return ReuseDecision{}, err
	}
	out := ReuseDecision{Status: "fingerprinted", BasisSHA256: fmt.Sprintf("%x", sha256.Sum256(key)), InputProjectSHA256: projectSHA,
		Reasons: []string{}, EvidenceBoundary: "Matching bytes and declared scoped QA support reuse of that saved result. The tool does not open DIALux, authenticate the reviewer, verify the design manifest or grant release approval."}
	p := in.Prior
	if p == nil {
		return out, nil
	}
	out.Status = "recalculate"
	if !digest(p.BasisSHA256) || !strings.EqualFold(p.BasisSHA256, out.BasisSHA256) {
		out.Reasons = append(out.Reasons, "basis_changed")
	}
	if !p.Completed || !p.CoverageVerified || p.QAStatus != "pass" {
		out.Reasons = append(out.Reasons, "prior_native_completion_or_qa_unverified")
	}
	if !digest(p.ResultSHA256) || !digest(p.QASHA256) || p.ResultPath == "" || p.QAPath == "" {
		out.Reasons = append(out.Reasons, "saved_artifact_evidence_missing")
	}
	if len(out.Reasons) > 0 {
		return out, nil
	}
	if !verifyQA(p, canonical) {
		out.Reasons = append(out.Reasons, "qa_record_unavailable_or_inconsistent")
		return out, nil
	}
	result, err := openEvidence(p.ResultPath, ".evo")
	if err != nil {
		out.Reasons = append(out.Reasons, "saved_result_unavailable")
		return out, nil
	}
	defer result.Close()
	gotSHA, err := evidenceSHA(ctx, result)
	if err != nil {
		if ctx.Err() != nil {
			return ReuseDecision{}, ctx.Err()
		}
		out.Reasons = append(out.Reasons, "saved_result_unavailable")
	} else if !strings.EqualFold(gotSHA, p.ResultSHA256) {
		out.Reasons = append(out.Reasons, "saved_result_changed")
	} else {
		out.Status = "reusable"
	}
	return out, nil
}

func canonicalReuseBasis(b ReuseBasis) (ReuseBasis, error) {
	if strings.TrimSpace(b.VendorBuild) == "" || !digest(b.ToolContractSHA256) || !digest(b.LightingInputsSHA256) ||
		!digest(b.CalculationSettingsSHA256) || !digest(b.CriteriaSHA256) {
		return ReuseBasis{}, fmt.Errorf("basis needs an observed vendor build and valid contract, lighting inputs, calculation settings and criteria SHA-256 values")
	}
	if b.Mode != "full_project" && b.Mode != "room_independent" {
		return ReuseBasis{}, fmt.Errorf("calculation mode must be full_project or room_independent")
	}
	if b.InterreflectionRequired == nil || (b.Mode == "room_independent" && *b.InterreflectionRequired) {
		return ReuseBasis{}, fmt.Errorf("interreflection must be explicit and requires full_project when it matters")
	}
	for _, set := range []*[]string{&b.RoomIDs, &b.SceneIDs, &b.SurfaceIDs} {
		ids := slices.Clone(*set)
		slices.Sort(ids)
		if len(ids) == 0 || len(ids) != len(slices.Compact(slices.Clone(ids))) {
			return ReuseBasis{}, fmt.Errorf("room, scene and surface scopes must be nonempty, with unique identifiers")
		}
		for _, id := range ids {
			if id == "" || strings.TrimSpace(id) != id {
				return ReuseBasis{}, fmt.Errorf("scope identifiers must be nonempty and trimmed")
			}
		}
		*set = ids
	}
	b.VendorBuild = strings.TrimSpace(b.VendorBuild)
	b.ToolContractSHA256 = strings.ToLower(b.ToolContractSHA256)
	b.LightingInputsSHA256 = strings.ToLower(b.LightingInputsSHA256)
	b.CalculationSettingsSHA256 = strings.ToLower(b.CalculationSettingsSHA256)
	b.CriteriaSHA256 = strings.ToLower(b.CriteriaSHA256)
	return b, nil
}

func openEvidence(path, extension string) (*os.File, error) {
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) || strings.HasPrefix(clean, `\\`) || !strings.EqualFold(filepath.Ext(clean), extension) {
		return nil, fmt.Errorf("an absolute local %s file is required", extension)
	}
	st, err := os.Stat(clean)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("evidence must be a regular file")
	}
	f, err := os.Open(clean)
	if err != nil {
		return nil, err
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) {
		f.Close()
		return nil, fmt.Errorf("evidence changed while opening")
	}
	return f, nil
}

func evidenceSHA(ctx context.Context, f *os.File) (string, error) {
	before, err := f.Stat()
	if err != nil {
		return "", err
	}
	h := sha256.New()
	buf := make([]byte, 128*1024)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, er := f.Read(buf)
		h.Write(buf[:n])
		total += int64(n)
		if er == io.EOF {
			break
		}
		if er != nil {
			return "", er
		}
	}
	after, err := os.Stat(f.Name())
	if err != nil || !os.SameFile(before, after) || before.Size() != total || after.Size() != total ||
		!before.ModTime().Equal(after.ModTime()) {
		return "", fmt.Errorf("evidence changed while hashing")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func verifyQA(p *SavedRun, b ReuseBasis) bool {
	file, err := openEvidence(p.QAPath, ".json")
	if err != nil {
		return false
	}
	defer file.Close()
	const maxQABytes = 4 << 20
	raw, err := io.ReadAll(io.LimitReader(file, maxQABytes+1))
	if err != nil || len(raw) > maxQABytes || !strings.EqualFold(p.QASHA256, fmt.Sprintf("%x", sha256.Sum256(raw))) {
		return false
	}
	var qa struct {
		Version  int    `json:"schema_version"`
		BasisSHA string `json:"calculation_basis_sha256"`
		Scope    string `json:"scope"`
		Overall  string `json:"overall"`
		Runtime  struct {
			DialuxVersion string `json:"dialux_version"`
			ContractSHA   string `json:"contract_sha256"`
		} `json:"runtime"`
		Checks []struct {
			Status   string `json:"status"`
			Evidence []struct {
				SHA string `json:"sha256"`
			} `json:"evidence"`
		} `json:"checks"`
	}
	mode := b.Mode
	if mode == "room_independent" {
		mode = "room_by_room"
	}
	if json.Unmarshal(raw, &qa) != nil || qa.Version != 1 || !strings.EqualFold(qa.BasisSHA, p.BasisSHA256) || qa.Overall != "pass" || qa.Scope != mode ||
		qa.Runtime.DialuxVersion != b.VendorBuild || !strings.EqualFold(qa.Runtime.ContractSHA, b.ToolContractSHA256) {
		return false
	}
	bound := false
	for _, check := range qa.Checks {
		if check.Status == "not_applicable" {
			continue
		}
		if check.Status != "pass" || len(check.Evidence) == 0 {
			return false
		}
		for _, evidence := range check.Evidence {
			if !digest(evidence.SHA) {
				return false
			}
			bound = bound || strings.EqualFold(evidence.SHA, p.ResultSHA256)
		}
	}
	return bound
}
