package cad

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/FaintGhost/go-dialux-mcp/internal/dxf"
)

var exportHeaderReplacer = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n", ".", "")
var exportColorCode = regexp.MustCompile(`(^|[^0-9])([89])([0-6][0-9])([^0-9]|$)`)
var exportResultRoom = regexp.MustCompile(`\((.+)\)\s*$`)

var exportTableColumns = map[string]string{
	"indice": "index", "index": "index", "#": "index",
	"fabricante": "source_manufacturer", "manufacturer": "source_manufacturer",
	"nombre del articulo": "source_article", "article name": "source_article", "item name": "source_article",
	"numero de articulo": "source_article_number", "article number": "source_article_number", "item number": "source_article_number",
	"lampara": "source_lamp", "lamp": "source_lamp",
	"flujo luminoso": "flux_lm", "luminous flux": "flux_lm",
	"factor de degradacion": "depreciation_factor", "degradation factor": "depreciation_factor", "depreciation factor": "depreciation_factor",
	"potencia de conexion": "power_w", "connected load": "power_w", "connection power": "power_w", "power": "power_w",
	"cantidad": "quantity", "quantity": "quantity",
	"nombre": "source_surface", "name": "source_surface",
	"parametros": "source_parameter", "parameters": "source_parameter", "parameter": "source_parameter",
	"min": "e_min_lx", "max": "e_max_lx", "media": "e_mean_lx", "average": "e_mean_lx", "mean": "e_mean_lx",
	"min/medio": "u0", "min/mean": "u0", "min/average": "u0", "min/avg": "u0",
	"min/max": "e_min_over_max",
}
var exportNumericColumns = map[string]bool{"flux_lm": true, "depreciation_factor": true, "power_w": true, "quantity": true, "e_min_lx": true, "e_max_lx": true, "e_mean_lx": true, "u0": true, "e_min_over_max": true}

func exportTables(doc *dxf.Document) ([]map[string]any, map[string]map[string]any) {
	types := []map[string]any{}
	results := map[string]map[string]any{}
	seen := map[string]bool{}
	for _, table := range doc.Entities {
		if table.Type != "ACAD_TABLE" {
			continue
		}
		for _, row := range exportTableRows(exportTableCells(doc, table)) {
			if _, ok := row["source_manufacturer"]; ok {
				for key, value := range exportColor(exportString(row["source_article"])) {
					row[key] = value
				}
				encoded, _ := json.Marshal(row)
				if !seen[string(encoded)] {
					seen[string(encoded)] = true
					types = append(types, row)
				}
			} else if surface := exportString(row["source_surface"]); surface != "" {
				if m := exportResultRoom.FindStringSubmatch(surface); m != nil {
					if _, exists := results[m[1]]; !exists {
						results[m[1]] = row
					}
				}
			}
		}
	}
	return types, results
}

func exportTableCells(doc *dxf.Document, table dxf.Entity) []string {
	name := table.Value(2)
	if name == "" {
		name = doc.BlockRecords[table.Value(343)]
	}
	block := doc.Blocks[name]
	if len(block) == 0 {
		return nil
	}
	view := &dxf.Document{Entities: block, Blocks: doc.Blocks, BlockRecords: doc.BlockRecords}
	cells := []string{}
	for _, e := range view.ExpandedEntities() {
		if e.Type == "MTEXT" {
			if text := strings.TrimSpace(e.Text()); text != "" {
				cells = append(cells, text)
			}
		}
	}
	return cells
}
func exportHeader(text string) string {
	return strings.Join(strings.Fields(exportHeaderReplacer.Replace(strings.ToLower(text))), " ")
}
func exportTableRows(cells []string) []map[string]any {
	first := -1
	for i, text := range cells {
		if text == "1" {
			first = i
			break
		}
	}
	if first < 0 {
		return nil
	}
	start := first - 1
	for start >= 0 && exportTableColumns[exportHeader(cells[start])] != "index" {
		start--
	}
	if start < 0 {
		return nil
	}
	width := first - start
	if width == 0 {
		return nil
	}
	headers := make([]string, width)
	recognized := 0
	for i, text := range cells[start:first] {
		headers[i] = exportTableColumns[exportHeader(text)]
		if headers[i] != "" {
			recognized++
		}
	}
	if recognized < 2 {
		return nil
	}
	rows := []map[string]any{}
	for i := first; i+width <= len(cells); i += width {
		row := map[string]any{}
		for j, key := range headers {
			if key == "" {
				continue
			}
			if exportNumericColumns[key] {
				row[key] = exportTableValue(cells[i+j])
			} else {
				row[key] = strings.TrimSpace(cells[i+j])
			}
		}
		if len(row) > 0 {
			rows = append(rows, row)
		}
	}
	return rows
}
func exportTableValue(text string) any {
	clean := strings.TrimSpace(strings.NewReplacer("lx", "", "lm", "", "W", "").Replace(text))
	if clean == "" || clean == "-" || clean == "–" || clean == "—" {
		return nil
	}
	value, err := strconv.ParseFloat(strings.ReplaceAll(clean, ",", "."), 64)
	if err != nil {
		return strings.TrimSpace(text)
	}
	if _, ok := exportNumber(value); !ok {
		return nil
	}
	return value
}
func exportColor(article string) map[string]any {
	m := exportColorCode.FindStringSubmatch(article)
	if m == nil {
		return nil
	}
	ra, _ := strconv.Atoi(m[2])
	temperature, _ := strconv.Atoi(m[3])
	code := m[2] + m[3]
	return map[string]any{"color_code": code, "ra_from_code": ra * 10, "color_temperature_k": temperature * 100, "derivation": "Inferred from industry color code " + code + " in the source article name; these are not measured lamp properties. Confirm Ra and color temperature in the luminaire datasheet."}
}
