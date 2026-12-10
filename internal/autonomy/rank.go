package autonomy

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// RankingInput compares already calculated variants on a single immutable design basis.
type RankingInput struct {
	BasisSHA256   string       `json:"basis_sha256" jsonschema:"Digest of common criteria, approved adjustable inputs, scene/surfaces, calculation settings and runtime contract"`
	Baseline      Evaluation   `json:"baseline"`
	Candidates    []Evaluation `json:"candidates" jsonschema:"Already calculated design variants, not a request to run DIALux"`
	MaxCandidates int          `json:"max_candidates" jsonschema:"Approved evaluation cap from 1 to 25"`
}

type Evaluation struct {
	ID              string  `json:"id"`
	BasisSHA256     string  `json:"basis_sha256"`
	QARecordSHA256  string  `json:"qa_record_sha256" jsonschema:"Digest of the actual checked result and its scoped QA record"`
	QAStatus        string  `json:"qa_status" jsonschema:"Declared scoped QA outcome: pass, fail or inconclusive"`
	InstalledPowerW float64 `json:"installed_power_w" jsonschema:"Actual documented installed power in watts for the common audited scope"`
}

type RankingResult struct {
	Objective        string             `json:"objective"`
	Status           string             `json:"status"`
	RankedIDs        []string           `json:"ranked_ids"`
	Excluded         []RankingExclusion `json:"excluded"`
	RecommendedID    string             `json:"recommended_id,omitempty"`
	PowerReductionW  *float64           `json:"power_reduction_w,omitempty"`
	EvidenceBoundary string             `json:"evidence_boundary"`
}

type RankingExclusion struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// RankCandidates judges supplied, comparable evidence without opening or altering a project.
func RankCandidates(in RankingInput) (RankingResult, error) {
	if !digest(in.BasisSHA256) {
		return RankingResult{}, fmt.Errorf("basis_sha256 must be a SHA-256 digest")
	}
	if in.MaxCandidates < 1 || in.MaxCandidates > 25 || len(in.Candidates) == 0 || len(in.Candidates) > in.MaxCandidates {
		return RankingResult{}, fmt.Errorf("provide at least one completed candidate within the explicit 1–25 cap")
	}
	validate := func(e Evaluation) error {
		if strings.TrimSpace(e.ID) == "" || !digest(e.BasisSHA256) || !digest(e.QARecordSHA256) ||
			e.InstalledPowerW <= 0 || math.IsNaN(e.InstalledPowerW) || math.IsInf(e.InstalledPowerW, 0) {
			return fmt.Errorf("each evaluation needs an ID, valid basis and QA digests, and finite positive documented power")
		}
		if e.QAStatus != "pass" && e.QAStatus != "fail" && e.QAStatus != "inconclusive" {
			return fmt.Errorf("unknown QA status for %q", e.ID)
		}
		return nil
	}
	if err := validate(in.Baseline); err != nil {
		return RankingResult{}, err
	}
	if !strings.EqualFold(in.Baseline.BasisSHA256, in.BasisSHA256) {
		return RankingResult{}, fmt.Errorf("baseline basis digest does not match the ranking basis")
	}
	seen := map[string]bool{in.Baseline.ID: true}
	result := RankingResult{Objective: "minimize_installed_power_w", Status: "no_eligible_candidate", RankedIDs: []string{}, Excluded: []RankingExclusion{},
		EvidenceBoundary: "Ranks declared QA-passing results on the same evidence basis. No calculation or QA verification is performed, and no design is accepted or released by this tool."}
	var eligible []Evaluation
	for _, c := range in.Candidates {
		if err := validate(c); err != nil {
			return RankingResult{}, err
		}
		if seen[c.ID] {
			return RankingResult{}, fmt.Errorf("duplicate evaluation ID %q", c.ID)
		}
		seen[c.ID] = true
		switch {
		case !strings.EqualFold(c.BasisSHA256, in.BasisSHA256):
			result.Excluded = append(result.Excluded, RankingExclusion{c.ID, "different_calculation_basis"})
		case c.QAStatus != "pass":
			result.Excluded = append(result.Excluded, RankingExclusion{c.ID, "qa_" + c.QAStatus})
		default:
			eligible = append(eligible, c)
		}
	}
	sort.Slice(eligible, func(i, j int) bool {
		if eligible[i].InstalledPowerW == eligible[j].InstalledPowerW {
			return eligible[i].ID < eligible[j].ID
		}
		return eligible[i].InstalledPowerW < eligible[j].InstalledPowerW
	})
	for _, c := range eligible {
		result.RankedIDs = append(result.RankedIDs, c.ID)
	}
	if len(eligible) > 0 {
		best := eligible[0]
		switch {
		case in.Baseline.QAStatus != "pass":
			result.Status, result.RecommendedID = "eligible_alternative_to_unqualified_baseline", best.ID
		case best.InstalledPowerW < in.Baseline.InstalledPowerW:
			delta := in.Baseline.InstalledPowerW - best.InstalledPowerW
			result.Status, result.RecommendedID, result.PowerReductionW = "lower_power_candidate", best.ID, &delta
		default:
			result.Status = "keep_baseline"
		}
	}
	return result, nil
}
