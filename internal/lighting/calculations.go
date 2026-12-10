package lighting

import (
	"fmt"
	"math"
	"strings"
)

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// Estimate applies only the lumen method. Every physical factor comes from the caller.
func Estimate(in EstimateInput) (EstimateResult, error) {
	for _, v := range []struct {
		name  string
		value float64
	}{
		{"area_m2", in.AreaM2}, {"target_average_lx", in.TargetAverageLX},
		{"luminaire_flux_lm", in.LuminaireFluxLM}, {"utilization_factor", in.UtilizationFactor},
		{"maintenance_factor", in.MaintenanceFactor},
	} {
		if !finite(v.value) || v.value <= 0 {
			return EstimateResult{}, fmt.Errorf("%s must be finite and positive", v.name)
		}
	}
	if in.UtilizationFactor > 1 || in.MaintenanceFactor > 1 {
		return EstimateResult{}, fmt.Errorf("utilization_factor and maintenance_factor must not exceed one")
	}
	for _, v := range []struct{ name, value string }{
		{"target_source", in.TargetSource}, {"flux_source", in.FluxSource},
		{"utilization_factor_source", in.UtilizationFactorSource}, {"maintenance_factor_source", in.MaintenanceFactorSource},
	} {
		if strings.TrimSpace(v.value) == "" {
			return EstimateResult{}, fmt.Errorf("%s is required; no lighting factors are assumed", v.name)
		}
	}
	if in.PowerPerLuminaireW != nil && (!finite(*in.PowerPerLuminaireW) || *in.PowerPerLuminaireW <= 0) {
		return EstimateResult{}, fmt.Errorf("power_per_luminaire_w must be finite and positive when supplied")
	}
	effectiveFlux := in.LuminaireFluxLM * in.UtilizationFactor * in.MaintenanceFactor
	demand := in.TargetAverageLX * in.AreaM2
	if !finite(demand) || !finite(effectiveFlux) || effectiveFlux <= 0 {
		return EstimateResult{}, fmt.Errorf("lumen-method inputs overflow or underflow the supported numeric range")
	}
	count := math.Ceil(demand / effectiveFlux)
	if !finite(count) || count < 1 || count > 1_000_000 {
		return EstimateResult{}, fmt.Errorf("estimated luminaire count must be between 1 and 1000000")
	}
	mean := count * effectiveFlux / in.AreaM2
	if !finite(mean) || mean <= 0 {
		return EstimateResult{}, fmt.Errorf("estimated illuminance exceeds supported numeric range")
	}
	out := EstimateResult{
		Count: int(count), EstimatedAverageLX: mean,
		Formula: "N = ceil(target_average_lx * area_m2 / (luminaire_flux_lm * utilization_factor * maintenance_factor)); estimated_average_lx = N * luminaire_flux_lm * utilization_factor * maintenance_factor / area_m2",
		Warnings: []string{
			"This lumen-method estimate depends on the supplied utilization and maintenance factors; validate the arrangement with DIALux photometric calculation.",
			"The estimate proves neither uniformity U0 nor glare UGR, and does not establish standards compliance.",
		},
	}
	if in.PowerPerLuminaireW != nil {
		power := count * *in.PowerPerLuminaireW / in.AreaM2
		if !finite(power) || power <= 0 {
			return EstimateResult{}, fmt.Errorf("estimated power density exceeds supported numeric range")
		}
		out.PowerDensityWM2 = &power
	}
	return out, nil
}

// CheckResults compares supplied DIALux evidence with cited criteria.
func CheckResults(in CheckInput) (CheckResult, error) {
	if in.CriteriaProfile != "" && !knownFrenchOfficeProfile(in.CriteriaProfile) {
		return CheckResult{}, fmt.Errorf("unknown criteria_profile %q; %s", in.CriteriaProfile, FrenchOfficeProfileOptions())
	}
	for _, v := range []struct {
		name        string
		value       *float64
		nonnegative bool
	}{
		{"average_lx", in.AverageLX, true}, {"minimum_lx", in.MinimumLX, true},
		{"uniformity_u0", in.UniformityU0, true}, {"ugr", in.UGR, false}, {"ra", in.Ra, false},
		{"criteria.minimum_average_lx", in.Criteria.MinimumAverageLX, true},
		{"criteria.minimum_lx", in.Criteria.MinimumLX, true},
		{"criteria.minimum_uniformity_u0", in.Criteria.MinimumUniformityU0, true},
		{"criteria.maximum_ugr", in.Criteria.MaximumUGR, false}, {"criteria.minimum_ra", in.Criteria.MinimumRa, false},
		{"expected_workplane_m", in.ExpectedWorkplaneM, true}, {"actual_workplane_m", in.ActualWorkplaneM, true},
		{"expected_marginal_band_m", in.ExpectedMarginalBandM, true}, {"actual_marginal_band_m", in.ActualMarginalBandM, true},
	} {
		if v.value != nil && (!finite(*v.value) || (v.nonnegative && *v.value < 0)) {
			suffix := ""
			if v.nonnegative {
				suffix = " and nonnegative"
			}
			return CheckResult{}, fmt.Errorf("%s must be finite%s", v.name, suffix)
		}
	}
	for _, v := range []*float64{in.UniformityU0, in.Criteria.MinimumUniformityU0} {
		if v != nil && *v > 1 {
			return CheckResult{}, fmt.Errorf("uniformity U0 must be between zero and one")
		}
	}
	for _, v := range []*float64{in.Ra, in.Criteria.MinimumRa} {
		if v != nil && *v > 100 {
			return CheckResult{}, fmt.Errorf("Ra must not exceed 100")
		}
	}
	if in.MinimumLX != nil && in.AverageLX != nil && *in.MinimumLX > *in.AverageLX {
		return CheckResult{}, fmt.Errorf("minimum_lx cannot exceed average_lx on the same surface")
	}
	uniformity := in.UniformityU0
	if in.AverageLX != nil && *in.AverageLX == 0 {
		uniformity = nil
	}
	if in.MinimumLX != nil && in.AverageLX != nil && *in.AverageLX > 0 {
		derived := *in.MinimumLX / *in.AverageLX
		// Reports often round U0 to two decimals; tolerate half the last shown decimal.
		if uniformity != nil && math.Abs(*uniformity-derived) > 0.005000001 {
			return CheckResult{}, fmt.Errorf("uniformity_u0 is inconsistent with minimum_lx / average_lx")
		}
		if uniformity == nil {
			uniformity = &derived
		}
	}
	out := CheckResult{
		Status: "pass", CriteriaSource: in.Criteria.Source, MeasurementSource: in.MeasurementSource,
		Warnings: []string{"This checks only the supplied criteria and evidence; it does not certify full standards compliance or independently verify DIALux results."},
	}
	contextReason := ""
	if in.CriteriaProfile != "" {
		out.Warnings = append(out.Warnings, "The office profile ID identifies the activity. Confirm the cited row, applicable thresholds, calculation surfaces and any additional requirements.")
		var missing []string
		for _, criterion := range []struct {
			name  string
			value *float64
		}{
			{"criteria.minimum_average_lx", in.Criteria.MinimumAverageLX},
			{"criteria.minimum_uniformity_u0", in.Criteria.MinimumUniformityU0},
			{"criteria.maximum_ugr", in.Criteria.MaximumUGR},
			{"criteria.minimum_ra", in.Criteria.MinimumRa},
		} {
			if criterion.value == nil {
				missing = append(missing, criterion.name)
			}
		}
		if len(missing) > 0 {
			contextReason = "Supply the cited criteria for " + strings.Join(missing, ", ") + "."
			out.Checks = append(out.Checks, CriterionCheck{Metric: "criteria_profile", Status: "inconclusive", Reason: contextReason})
		}
	}
	if strings.TrimSpace(in.Criteria.Source) == "" {
		contextReason += " A citation for the criteria is missing."
	}
	if strings.TrimSpace(in.MeasurementSource) == "" {
		contextReason += " The DIALux measurement source is missing."
	}
	for _, surface := range []struct {
		name             string
		expected, actual *float64
	}{
		{"workplane_m", in.ExpectedWorkplaneM, in.ActualWorkplaneM},
		{"marginal_band_m", in.ExpectedMarginalBandM, in.ActualMarginalBandM},
	} {
		check := CriterionCheck{Metric: surface.name, Status: "pass", Measured: surface.actual, Required: surface.expected, Direction: "equal"}
		if surface.expected == nil || surface.actual == nil {
			check.Status, check.Reason = "inconclusive", "Required and actual calculation-surface values are both needed."
		} else if math.Abs(*surface.expected-*surface.actual) > 1e-9 {
			check.Status, check.Reason = "inconclusive", "DIALux used a different calculation surface from the required surface."
		}
		if check.Status == "inconclusive" {
			contextReason += " " + surface.name + ": " + check.Reason
		}
		out.Checks = append(out.Checks, check)
	}
	count := 0
	for _, v := range []struct {
		name               string
		measured, required *float64
		maximum            bool
	}{
		{"average_lx", in.AverageLX, in.Criteria.MinimumAverageLX, false},
		{"minimum_lx", in.MinimumLX, in.Criteria.MinimumLX, false},
		{"uniformity_u0", uniformity, in.Criteria.MinimumUniformityU0, false},
		{"ugr", in.UGR, in.Criteria.MaximumUGR, true}, {"ra", in.Ra, in.Criteria.MinimumRa, false},
	} {
		if v.required == nil {
			continue
		}
		count++
		check := CriterionCheck{Metric: v.name, Status: "pass", Measured: v.measured, Required: v.required, Direction: "minimum"}
		if v.maximum {
			check.Direction = "maximum"
		}
		switch {
		case contextReason != "":
			check.Status, check.Reason = "inconclusive", strings.TrimSpace(contextReason)
		case v.measured == nil:
			check.Status, check.Reason = "inconclusive", "The measured value is missing."
		case v.maximum && *v.measured > *v.required, !v.maximum && *v.measured < *v.required:
			check.Status = "fail"
		}
		out.Checks = append(out.Checks, check)
	}
	if count == 0 {
		out.Checks = append(out.Checks, CriterionCheck{Metric: "criteria", Status: "inconclusive", Reason: "No numerical criteria were supplied; no standard values are assumed."})
	}
	for _, check := range out.Checks {
		if check.Status == "inconclusive" {
			out.Status = "inconclusive"
			break
		}
		if check.Status == "fail" {
			out.Status = "fail"
		}
	}
	return out, nil
}
