package server

import (
	"context"
	"fmt"
	"math"
	"strings"
	"unicode"

	"github.com/FaintGhost/go-dialux-mcp/internal/cad"
	"github.com/FaintGhost/go-dialux-mcp/internal/pdfdoc"
)

// checkExport compares reported values only. A DWG result table cannot establish
// complete compliance, actual Ra, glare, or the workplane of a 2D export.
func checkExport(ctx context.Context, root string, in ExportCheckInput) (map[string]any, error) {
	project, err := cad.ReadExport(ctx, root, in.Path)
	if err != nil {
		return nil, err
	}
	checked, unresolved, uncalculated := []map[string]any{}, []map[string]any{}, []map[string]any{}
	counts := map[string]int{"pass_for_checked_metrics": 0, "fail": 0, "cannot_assess": 0}
	for _, room := range exportMaps(project["rooms"]) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name, _ := room["name"].(string)
		sourceName, _ := room["source_name"].(string)
		results, _ := room["results"].(map[string]any)
		_, hasMean := exportNumber(results["e_mean_lx"])
		fixtures, hasFixtures := exportNumber(room["luminaires"])
		if !hasMean || !hasFixtures || fixtures <= 0 {
			reason := "No calculated mean illuminance is present."
			if !hasFixtures || fixtures <= 0 {
				reason = "No assigned luminaires are reported; incoming light alone does not establish a designed lighting installation."
			}
			uncalculated = append(uncalculated, map[string]any{"room": name, "source_name": sourceName, "floor": room["floor"], "reason": reason, "e_mean_lx": results["e_mean_lx"]})
			continue
		}
		reference := exportReference(name, sourceName, in.References)
		if reference == "" {
			query := strings.TrimSpace(strings.Map(func(r rune) rune {
				if unicode.IsDigit(r) {
					return -1
				}
				return r
			}, sourceName))
			candidates := []map[string]any{}
			if query != "" {
				matches, err := pdfdoc.Search(ctx, root, query, in.PDFPath, 0, 6)
				if err != nil {
					return nil, err
				}
				candidates = exportMaps(matches["rows"])
			}
			unresolved = append(unresolved, map[string]any{"room": name, "source_name": sourceName, "floor": room["floor"], "measured": results, "candidates": candidates, "needed": "Confirm one standard row for this room. Missing or ambiguous mappings are never selected automatically."})
			continue
		}
		required, err := pdfdoc.Requirements(ctx, root, reference, in.PDFPath)
		if err != nil {
			return nil, err
		}
		if message, exists := required["error"]; exists {
			unresolved = append(unresolved, map[string]any{"room": name, "source_name": sourceName, "reference": reference, "needed": message})
			continue
		}
		row := assessExportRoom(room, required, in)
		if utilization, ok := exportUtilization(room, exportMaps(project["project_luminaires"])); ok {
			row["implicit_room_utilization"] = utilization
		}
		counts[row["status"].(string)]++
		checked = append(checked, row)
	}
	return map[string]any{
		"file": project["file"], "variant": project["variant"], "floors": project["floors"],
		"project_luminaires": project["project_luminaires"], "criterion": in.Criterion,
		"checked_rooms": checked, "without_standard_reference": unresolved, "not_calculated": uncalculated,
		"comparison_scope":         "Reported mean illuminance and uniformity on the exported calculation surface only.",
		"full_compliance_verified": false,
		"not_checked_here":         "Actual Ra, UGR, wall/ceiling/surround illuminance and any missing calculation-surface evidence require the DIALux report and product data. Product-name color codes are not measurements.",
		"summary":                  fmt.Sprintf("%d room(s) pass the checked metrics, %d fail, %d cannot be assessed, %d need a confirmed standard row, and %d have no comparable calculated installation.", counts["pass_for_checked_metrics"], counts["fail"], counts["cannot_assess"], len(unresolved), len(uncalculated)),
	}, nil
}

func assessExportRoom(room, required map[string]any, in ExportCheckInput) map[string]any {
	results, _ := room["results"].(map[string]any)
	checks, passes, fails, unchecked := []map[string]any{}, []string{}, []string{}, []string{"Actual Ra", "UGR", "Wall, ceiling and surrounding-area illuminance"}
	status := "pass_for_checked_metrics"
	criterion := in.Criterion
	if criterion == "" {
		criterion = "required"
	}
	metrics := []struct{ name, actual, limit string }{}
	if criterion != "modified" {
		metrics = append(metrics, struct{ name, actual, limit string }{"required_mean_illuminance", "e_mean_lx", "Em_required_lx"})
	}
	if criterion != "required" {
		metrics = append(metrics, struct{ name, actual, limit string }{"modified_mean_illuminance", "e_mean_lx", "Em_modified_lx"})
	}
	metrics = append(metrics, struct{ name, actual, limit string }{"uniformity_u0", "u0", "Uo"})
	incomplete := false
	for _, metric := range metrics {
		actual, actualOK := exportNumber(results[metric.actual])
		limit, limitOK := exportNumber(required[metric.limit])
		check := map[string]any{"metric": metric.name, "measured": results[metric.actual], "required": required[metric.limit], "status": "inconclusive"}
		if !actualOK || !limitOK || actual < 0 || limit < 0 {
			incomplete = true
			unchecked = append(unchecked, metric.name)
			check["reason"] = "The measured value or cited numerical requirement is missing or invalid."
		} else if actual < limit*0.99 {
			check["status"] = "fail"
			fails = append(fails, metric.name)
			status = "fail"
		} else {
			check["status"] = "pass"
			passes = append(passes, metric.name)
		}
		checks = append(checks, check)
	}
	warnings := []string{"The 1% comparison tolerance accounts for rounded DWG result tables; it does not change the cited limits."}
	if _, ok := exportNumber(room["workplane_height_m"]); !ok {
		unchecked = append(unchecked, "Calculation workplane height")
	}
	if in.MarginalBandM != nil {
		margin, known := exportNumber(room["calculation_margin_m"])
		if !known || margin < *in.MarginalBandM-0.1 {
			incomplete = true
			warnings = append(warnings, "The exported calculation inset is unknown or too small for the specified marginal band. Set the correct surface in DIALux and recalculate before judging the design.")
		}
		warnings = append(warnings, "A calculation-grid inset includes half a grid step; it is not a direct measurement of the excluded marginal band.")
	}
	if incomplete {
		status = "cannot_assess"
	}
	row := map[string]any{"room": room["name"], "source_name": room["source_name"], "floor": room["floor"], "reference": required["reference"], "source_area_type": required["source_area_type"], "citation": required["citation"], "area_m2": room["area_m2"], "luminaires": room["luminaires"], "measured": results, "required": required, "checks": checks, "passes": passes, "fails": fails, "not_checked": unchecked, "status": status, "warnings": warnings}
	return row
}

func exportReference(name, source string, references map[string]string) string {
	for _, exact := range []bool{true, false} {
		match := ""
		for key, reference := range references {
			key = strings.ToLower(strings.TrimSpace(key))
			if key == "" {
				continue
			}
			matches := strings.EqualFold(key, name) || strings.EqualFold(key, source)
			if !exact {
				matches = strings.Contains(strings.ToLower(name), key) || strings.Contains(strings.ToLower(source), key)
			}
			if !matches {
				continue
			}
			if match != "" && match != reference {
				return ""
			}
			match = reference
		}
		if match != "" {
			return match
		}
	}
	return ""
}

func exportNumber(value any) (float64, bool) {
	var number float64
	switch v := value.(type) {
	case float64:
		number = v
	case int:
		number = float64(v)
	case int64:
		number = float64(v)
	default:
		return 0, false
	}
	return number, !math.IsNaN(number) && !math.IsInf(number, 0)
}

func exportMaps(value any) []map[string]any {
	if rows, ok := value.([]map[string]any); ok {
		return rows
	}
	rows := []map[string]any{}
	if values, ok := value.([]any); ok {
		for _, value := range values {
			if row, ok := value.(map[string]any); ok {
				rows = append(rows, row)
			}
		}
	}
	return rows
}

func exportUtilization(room map[string]any, types []map[string]any) (float64, bool) {
	results, _ := room["results"].(map[string]any)
	mean, meanOK := exportNumber(results["e_mean_lx"])
	area, areaOK := exportNumber(room["area_m2"])
	count, countOK := exportNumber(room["luminaires"])
	placements := exportMaps(room["placed_luminaires"])
	if !meanOK || !areaOK || !countOK || count != float64(len(placements)) || count <= 0 {
		return 0, false
	}
	maintainedFlux := 0.0
	for _, placement := range placements {
		label, _ := placement["type"].(string)
		fields := strings.Fields(label)
		if len(fields) == 0 {
			return 0, false
		}
		found := false
		for _, product := range types {
			if fmt.Sprint(product["index"]) != fields[len(fields)-1] {
				continue
			}
			flux, fluxOK := exportNumber(product["flux_lm"])
			factor, factorOK := exportNumber(product["depreciation_factor"])
			if !fluxOK || !factorOK || flux <= 0 || factor <= 0 {
				return 0, false
			}
			maintainedFlux += flux * factor
			found = true
			break
		}
		if !found {
			return 0, false
		}
	}
	return math.Round(mean*area/maintainedFlux*1000) / 1000, true
}
