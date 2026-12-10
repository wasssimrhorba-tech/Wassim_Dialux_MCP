package cad

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/FaintGhost/go-dialux-mcp/internal/dxf"
)

type planText struct {
	x, y, height float64
	content      string
}

var accentReplacer = strings.NewReplacer("á", "a", "à", "a", "ä", "a", "â", "a", "é", "e", "è", "e", "ë", "e", "ê", "e", "í", "i", "ì", "i", "ï", "i", "î", "i", "ó", "o", "ò", "o", "ö", "o", "ô", "o", "ú", "u", "ù", "u", "ü", "u", "û", "u", "ñ", "n", "ç", "c")

func normalizePlanText(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, accentReplacer.Replace(strings.ToLower(s))))
}

const exerciseNumber = `(\d+(?:[.,]\d+)?)`

var exercisePatterns = []struct {
	key     string
	pattern *regexp.Regexp
}{
	{"room_height_m", regexp.MustCompile(`(?:altura de (?:la )?sala:?\s*` + exerciseNumber + `\s*m|room height:?\s*` + exerciseNumber + `)`)},
	{"wall_thickness_m", regexp.MustCompile(`(?:espesor de (?:la )?pared:?\s*` + exerciseNumber + `\s*m|wall thickness:?\s*` + exerciseNumber + `)`)},
	{"workplane_height_m", regexp.MustCompile(`(?:altura (?:del )?plano (?:de )?trabajo:?\s*` + exerciseNumber + `|workplane height:?\s*` + exerciseNumber + `)`)},
	{"marginal_band_m", regexp.MustCompile(`(?:zona marginal:?\s*` + exerciseNumber + `|marginal band:?\s*` + exerciseNumber + `)`)},
	{"maintenance_factor", regexp.MustCompile(`(?:factor de mantenimiento:?\s*` + exerciseNumber + `|maintenance factor:?\s*` + exerciseNumber + `)`)},
}
var leadingReference = regexp.MustCompile(`^(\d+(?:\.\d+){1,2})\s+(.+)$`)
var trailingReference = regexp.MustCompile(`(?i)(?:normativa de (?:la |el )?|standard for )(.+?):\s*(\d+(?:\.\d+){1,2})\s*$`)
var targetHeading = regexp.MustCompile(`^(?:sobre (?:el|la|los|las)|about|for)\s+(.+)$`)
var numberedLabel = regexp.MustCompile(`^(.+?)\s+(\d+)$`)
var knownPlanNames = map[string]string{
	"aula": "Classroom", "sala": "Room", "local": "Room", "planta": "Floor", "bano": "Bathroom", "banos": "Bathrooms", "aseo": "Toilet", "aseos": "Toilets", "oficina": "Office", "oficinas": "Offices", "archivos": "Archives", "pasillo": "Corridor", "almacen": "Storage room", "vestibulo": "Lobby", "ascensor": "Lift", "planta baja": "Ground floor", "planta segunda": "Second floor", "planta tercera": "Third floor", "segunda planta": "Second floor", "tercera planta": "Third floor", "segunda": "Second floor", "tercera": "Third floor", "sala para atencion medica": "Medical treatment room", "sala para actividad sanitaria (iluminacion general)": "Healthcare room (general lighting)", "zona frente al ascensor": "Area in front of the lift", "oficina (escritura, escritura a maquina...)": "Office (writing and typing)", "areas de circulacion y pasillos": "Circulation areas and corridors", "office": "Office", "corridor": "Corridor", "archive": "Archive", "restroom": "Restroom", "floor": "Floor", "bathroom": "Bathroom", "classroom": "Classroom",
}

func planDisplayName(source, fallback string) string {
	n := normalizePlanText(source)
	if display, ok := knownPlanNames[n]; ok {
		return display
	}
	if m := numberedLabel.FindStringSubmatch(n); m != nil {
		if display, ok := knownPlanNames[m[1]]; ok {
			return display + " " + m[2]
		}
	}
	return fallback
}
func exerciseLines(texts []planText) []string {
	var out []string
	for _, t := range texts {
		for _, line := range strings.Split(strings.ReplaceAll(t.content, "\r", "\n"), "\n") {
			if line = strings.TrimSpace(line); line != "" {
				out = append(out, line)
			}
		}
	}
	return out
}
func interpretExercise(texts []planText) map[string]any {
	data := map[string]any{}
	notes := []string{}
	seen := map[string]bool{}
	for _, line := range exerciseLines(texts) {
		plain := normalizePlanText(line)
		recognized := false
		for _, parameter := range exercisePatterns {
			if match := parameter.pattern.FindStringSubmatch(plain); match != nil {
				for _, group := range match[1:] {
					if group != "" {
						value, _ := strconv.ParseFloat(strings.ReplaceAll(group, ",", "."), 64)
						data[parameter.key] = value
						break
					}
				}
				recognized = true
			}
		}
		if (strings.Contains(plain, "espesor de pared") || strings.Contains(plain, "wall thickness")) && strings.Contains(plain, "variable") {
			data["wall_thickness_m"] = "variable"
		}
		if m := leadingReference.FindStringSubmatch(line); m != nil {
			data["standard_reference"] = m[1]
			data["source_use"] = strings.TrimSpace(m[2])
			recognized = true
		} else if m := trailingReference.FindStringSubmatch(line); m != nil {
			data["standard_reference"] = m[2]
			if _, ok := data["source_use"]; !ok {
				data["source_use"] = strings.TrimSpace(m[1])
			}
			if !seen[line] {
				notes = append(notes, line)
				seen[line] = true
			}
			recognized = true
		} else if strings.HasPrefix(plain, "sala para") || strings.HasPrefix(plain, "room for") {
			if _, ok := data["source_use"]; !ok {
				data["source_use"] = line
			}
			recognized = true
		}
		if strings.Contains(plain, "no iluminar") || strings.Contains(plain, "do not light") {
			data["do_not_light"] = true
		}
		if (!recognized || strings.Contains(line, "/")) && !seen[line] {
			notes = append(notes, line)
			seen[line] = true
		}
	}
	if len(notes) > 0 {
		data["source_notes"] = notes
	}
	return data
}
func exerciseBlocks(texts []planText) [][]planText {
	pending := append([]planText(nil), texts...)
	sort.SliceStable(pending, func(i, j int) bool { return pending[i].y > pending[j].y })
	var groups [][]planText
	for _, t := range pending {
		found := false
		for i, g := range groups {
			last := g[len(g)-1]
			dy := last.y - t.y
			if math.Abs(last.x-t.x) <= 1.5 && dy > 0 && dy <= 3.5*math.Max(last.height, t.height) {
				groups[i] = append(groups[i], t)
				found = true
				break
			}
		}
		if !found {
			groups = append(groups, []planText{t})
		}
	}
	return groups
}
func collectPlanTexts(entities []dxf.Entity, factor float64) []planText {
	var out []planText
	for _, e := range entities {
		if e.Type != "TEXT" && e.Type != "MTEXT" && e.Type != "ATTRIB" {
			continue
		}
		text := e.Text()
		if strings.TrimSpace(text) == "" {
			continue
		}
		point := e.Point(10)
		if e.Type == "TEXT" && (e.Int(72) != 0 || e.Int(73) != 0) && e.Value(11) != "" {
			point = e.Point(11)
		}
		out = append(out, planText{point.X * factor, point.Y * factor, e.Float(40) * factor, text})
	}
	return out
}
