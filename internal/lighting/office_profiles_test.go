package lighting

import (
	"strings"
	"testing"
)

func TestOfficeProfileIDsDoNotSupplyCriteria(t *testing.T) {
	for _, row := range []string{"34_1", "34_2", "34_3", "34_4", "34_5_1", "34_5_2", "34_6", "34_7"} {
		t.Run(row, func(t *testing.T) {
			in := checkFixture()
			in.CriteriaProfile = "inrs_nf_en_12464_1_" + row
			in.Criteria = Criteria{}
			got, err := CheckResults(in)
			if err != nil || got.Status != "inconclusive" || got.CriteriaSource != "" {
				t.Fatalf("expected incomplete evidence for an activity ID alone: %+v, %v", got, err)
			}
			found := false
			for _, check := range got.Checks {
				if check.Metric == "criteria_profile" && check.Status == "inconclusive" {
					for _, field := range []string{"minimum_average_lx", "minimum_uniformity_u0", "maximum_ugr", "minimum_ra"} {
						if !strings.Contains(check.Reason, "criteria."+field) {
							t.Errorf("missing guidance for %s in %q", field, check.Reason)
						}
					}
					found = true
				}
				if check.Metric == "average_lx" || check.Metric == "uniformity_u0" || check.Metric == "ugr" || check.Metric == "ra" {
					t.Errorf("profile supplied a standard limit: %+v", check)
				}
			}
			if !found {
				t.Fatalf("missing profile evidence check: %+v", got)
			}
		})
	}
	in := checkFixture()
	in.CriteriaProfile = "inrs_nf_en_12464_1_34_999"
	if _, err := CheckResults(in); err == nil {
		t.Fatal("unknown activity ID was accepted")
	}
}

func TestOfficeProfileRequiresCompleteCitedCriteria(t *testing.T) {
	in := checkFixture()
	in.CriteriaProfile = "inrs_nf_en_12464_1_34_6"
	in.Criteria = Criteria{
		Source: "synthetic exercise specification, tests only", MinimumAverageLX: ptr(479),
		MinimumUniformityU0: ptr(0.55), MaximumUGR: ptr(23), MinimumRa: ptr(76),
	}
	got, err := CheckResults(in)
	if err != nil || got.Status != "pass" || got.CriteriaSource != in.Criteria.Source {
		t.Fatalf("expected the cited synthetic limits to pass: %+v, %v", got, err)
	}
	for _, check := range got.Checks {
		if check.Metric == "average_lx" && (check.Required == nil || *check.Required != 479) {
			t.Fatalf("supplied synthetic limit was replaced: %+v", check)
		}
	}

	in.Criteria.MinimumAverageLX = ptr(501)
	got, err = CheckResults(in)
	if err != nil || got.Status != "fail" {
		t.Fatalf("expected failure against the new supplied threshold: %+v, %v", got, err)
	}

	in.Criteria.MaximumUGR = nil
	got, err = CheckResults(in)
	if err != nil || got.Status != "inconclusive" {
		t.Fatalf("expected one missing criterion to be inconclusive: %+v, %v", got, err)
	}

	in.Criteria.MaximumUGR = ptr(23)
	in.Criteria.Source = "  "
	got, err = CheckResults(in)
	if err != nil || got.Status != "inconclusive" {
		t.Fatalf("expected uncited criteria to be inconclusive: %+v, %v", got, err)
	}
}
