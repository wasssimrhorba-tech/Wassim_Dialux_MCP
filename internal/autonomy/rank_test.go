package autonomy

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

func rankingFixture() RankingInput {
	basis, qa := strings.Repeat("a", 64), strings.Repeat("b", 64)
	return RankingInput{
		BasisSHA256: basis,
		Baseline: Evaluation{ID: "baseline", BasisSHA256: basis, QARecordSHA256: qa,
			QAStatus: "pass", InstalledPowerW: 100},
		Candidates: []Evaluation{{ID: "variant-a", BasisSHA256: basis, QARecordSHA256: qa,
			QAStatus: "pass", InstalledPowerW: 80}},
		MaxCandidates: 10,
	}
}

func TestRankCandidatesScopesEligibilityAndBreaksTies(t *testing.T) {
	in := rankingFixture()
	candidate := in.Candidates[0]
	z, failed, unknown, other, high := candidate, candidate, candidate, candidate, candidate
	z.ID = "variant-z"
	failed.ID, failed.QAStatus, failed.InstalledPowerW = "failed", "fail", 1
	unknown.ID, unknown.QAStatus, unknown.InstalledPowerW = "unknown", "inconclusive", 2
	other.ID, other.BasisSHA256, other.InstalledPowerW = "other-basis", strings.Repeat("c", 64), 3
	high.ID, high.InstalledPowerW = "variant-high", 90
	// Digests are hexadecimal identifiers. Their casing does not change the basis.
	candidate.BasisSHA256 = strings.ToUpper(candidate.BasisSHA256)
	in.Candidates = []Evaluation{z, failed, unknown, other, high, candidate}
	out, err := RankCandidates(in)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"variant-a", "variant-z", "variant-high"}; !reflect.DeepEqual(out.RankedIDs, want) {
		t.Errorf("ranked IDs: got %v, want %v", out.RankedIDs, want)
	}
	if want := []RankingExclusion{{ID: "failed", Reason: "qa_fail"}, {ID: "unknown", Reason: "qa_inconclusive"}, {ID: "other-basis", Reason: "different_calculation_basis"}}; !reflect.DeepEqual(out.Excluded, want) {
		t.Errorf("excluded: got %+v, want %+v", out.Excluded, want)
	}
	if out.Status != "lower_power_candidate" || out.RecommendedID != "variant-a" || out.PowerReductionW == nil || *out.PowerReductionW != 20 {
		t.Errorf("recommendation lost the documented improvement: %+v", out)
	}
	if in.Candidates[0].ID != "variant-z" {
		t.Error("ranking changed the caller's evaluation order")
	}
}

func TestRankCandidatesDoesNotClaimUnprovenPowerReduction(t *testing.T) {
	for _, c := range []struct {
		name, baselineQA, candidateQA string
		power                         float64
		status, recommendation        string
	}{
		{"no candidate passed QA", "pass", "fail", 80, "no_eligible_candidate", ""},
		{"equal power keeps baseline", "pass", "pass", 100, "keep_baseline", ""},
		{"higher power keeps baseline", "pass", "pass", 110, "keep_baseline", ""},
		{"unqualified baseline", "inconclusive", "pass", 80, "eligible_alternative_to_unqualified_baseline", "variant-a"},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := rankingFixture()
			in.Baseline.QAStatus = c.baselineQA
			in.Candidates[0].QAStatus = c.candidateQA
			in.Candidates[0].InstalledPowerW = c.power
			out, err := RankCandidates(in)
			if err != nil {
				t.Fatal(err)
			}
			if out.Status != c.status || out.RecommendedID != c.recommendation || out.PowerReductionW != nil {
				t.Errorf("unexpected decision: %+v", out)
			}
		})
	}
}

func TestRankCandidatesRejectsInvalidEvidence(t *testing.T) {
	for _, c := range []struct {
		name   string
		mutate func(*RankingInput)
	}{
		{"basis is not a SHA-256", func(in *RankingInput) { in.BasisSHA256 = "source.pdf" }},
		{"baseline does not match comparison basis", func(in *RankingInput) { in.Baseline.BasisSHA256 = strings.Repeat("c", 64) }},
		{"no approved cap", func(in *RankingInput) { in.MaxCandidates = 0 }},
		{"cap above upper bound", func(in *RankingInput) { in.MaxCandidates = 26 }},
		{"empty candidate set", func(in *RankingInput) { in.Candidates = nil }},
		{"candidate count exceeds cap", func(in *RankingInput) {
			in.MaxCandidates = 1
			other := in.Candidates[0]
			other.ID = "variant-b"
			in.Candidates = append(in.Candidates, other)
		}},
		{"duplicate ID conflicts with baseline", func(in *RankingInput) { in.Candidates[0].ID = in.Baseline.ID }},
		{"duplicate candidate ID", func(in *RankingInput) { in.Candidates = append(in.Candidates, in.Candidates[0]) }},
		{"missing QA digest", func(in *RankingInput) { in.Candidates[0].QARecordSHA256 = "" }},
		{"garbled QA status", func(in *RankingInput) { in.Candidates[0].QAStatus = "approved" }},
		{"missing measured power", func(in *RankingInput) { in.Candidates[0].InstalledPowerW = 0 }},
		{"NaN power", func(in *RankingInput) { in.Candidates[0].InstalledPowerW = math.NaN() }},
		{"infinite power", func(in *RankingInput) { in.Candidates[0].InstalledPowerW = math.Inf(1) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := rankingFixture()
			c.mutate(&in)
			if out, err := RankCandidates(in); err == nil {
				t.Errorf("malformed comparison was ranked: %+v", out)
			}
		})
	}
}
