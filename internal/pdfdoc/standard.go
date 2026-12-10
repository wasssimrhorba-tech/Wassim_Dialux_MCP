package pdfdoc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/klippa-app/go-pdfium/requests"
	"golang.org/x/text/unicode/norm"
)

var columns = []string{"Em_required_lx", "Em_modified_lx", "Uo", "Ra", "RUGL", "Em_z_lx", "Em_wall_lx", "Em_ceiling_lx"}
var tableTitle = regexp.MustCompile(`(?i)^(?:Tabla|Table)\s+(\d+)\s*[–—-]\s*(.+)$`)
var referencePattern = regexp.MustCompile(`^\d+(?:\.\d+){1,2}$`)
var numberPattern = regexp.MustCompile(`^(?:\d{1,3}(?:[ \x{00a0}]?\d{3})?|\d+[,.]\d+|–|—|-)$`)

func normalized(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return unicode.ToLower(r)
	}, norm.NFD.String(s))
}

func standardPath(root, path string) (string, error) {
	if strings.TrimSpace(path) != "" {
		return path, nil
	}
	dir := filepath.Join(root, "material", "standards")
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".pdf") {
			return filepath.Join(dir, entry.Name()), nil
		}
	}
	return "", fmt.Errorf("no standard PDF was found in %s; place your licensed UNE-EN 12464-1 PDF there or provide pdf_path", dir)
}

type standardCache struct {
	Version int                       `json:"version"`
	SHA256  string                    `json:"sha256"`
	Rows    map[string]map[string]any `json:"rows"`
}

type standardParser struct {
	tableNumber, title string
	anchors            map[string]float64
	header             []Word
	current            *standardRow
	rows               map[string]*standardRow
	order              []string
}
type standardRow struct {
	reference, title string
	page             int
	area, notes      []string
	values           map[string]any
	conflict         bool
}

func lines(words []Word) [][]Word {
	sorted := append([]Word(nil), words...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i].BBoxPT, sorted[j].BBoxPT
		if math.Round(a[1]) == math.Round(b[1]) {
			return a[0] < b[0]
		}
		return math.Round(a[1]) < math.Round(b[1])
	})
	var result [][]Word
	rowBottom := math.Inf(-1)
	for _, word := range sorted {
		word.Text = strings.TrimSpace(word.Text)
		if word.Text == "" {
			continue
		}
		if len(result) > 0 && (word.BBoxPT[1] < rowBottom || math.Abs(result[len(result)-1][0].BBoxPT[1]-word.BBoxPT[1]) < 3) {
			result[len(result)-1] = append(result[len(result)-1], word)
			rowBottom = math.Max(rowBottom, word.BBoxPT[3])
		} else {
			result = append(result, []Word{word})
			rowBottom = word.BBoxPT[3]
		}
	}
	for _, line := range result {
		sort.SliceStable(line, func(i, j int) bool { return line[i].BBoxPT[0] < line[j].BBoxPT[0] })
	}
	return result
}

func wordCenter(w Word) float64 { return (w.BBoxPT[0] + w.BBoxPT[2]) / 2 }
func lineText(line []Word) string {
	parts := make([]string, len(line))
	for i, w := range line {
		parts[i] = w.Text
	}
	return strings.Join(parts, " ")
}

// Each table owns its anchors: adjacent tables on one page can use different columns.
func headerAnchors(header []Word) map[string]float64 {
	anchors := map[string]float64{}
	for _, w := range header {
		text := normalized(w.Text)
		switch {
		case strings.HasPrefix(text, "requerido") || strings.HasPrefix(text, "required"):
			anchors["Em_required_lx"] = wordCenter(w)
		case strings.HasPrefix(text, "modificado") || strings.HasPrefix(text, "modified"):
			anchors["Em_modified_lx"] = wordCenter(w)
		case text == "uo" || text == "u0" || text == "u₀":
			anchors["Uo"] = wordCenter(w)
		case text == "ra":
			anchors["Ra"] = wordCenter(w)
		case text == "rugl":
			anchors["RUGL"] = wordCenter(w)
		}
	}
	for _, pair := range [][3]string{{"U", "o", "Uo"}, {"U", "0", "Uo"}, {"R", "a", "Ra"}, {"R", "UGL", "RUGL"}} {
		if _, ok := anchors[pair[2]]; ok {
			continue
		}
		for _, a := range header {
			for _, b := range header {
				if a.Text == pair[0] && b.Text == pair[1] && math.Abs(b.BBoxPT[0]-a.BBoxPT[2]) < 3 && math.Abs(a.BBoxPT[1]-b.BBoxPT[1]) < 7 {
					anchors[pair[2]] = (math.Min(a.BBoxPT[0], b.BBoxPT[0]) + math.Max(a.BBoxPT[2], b.BBoxPT[2])) / 2
				}
			}
		}
	}
	for _, column := range columns[:5] {
		if _, ok := anchors[column]; !ok {
			return nil
		}
	}
	var lx []float64
	for _, w := range header {
		if strings.EqualFold(w.Text, "lx") && wordCenter(w) > anchors["RUGL"] {
			lx = append(lx, wordCenter(w))
		}
	}
	sort.Float64s(lx)
	if len(lx) != 3 {
		return nil
	}
	for i, column := range columns[5:] {
		anchors[column] = lx[i]
	}
	for i := 1; i < len(columns); i++ {
		if anchors[columns[i]] <= anchors[columns[i-1]] {
			return nil
		}
	}
	return anchors
}

func (parser *standardParser) page(number int, words []Word) {
	// Repeated continuation-page headers must be read again; row prose can continue before them.
	parser.anchors = nil
	parser.header = nil
	for _, line := range lines(words) {
		text := lineText(line)
		if match := tableTitle.FindStringSubmatch(text); match != nil {
			same := parser.tableNumber == match[1]
			parser.tableNumber = match[1]
			if !same {
				parser.current = nil
				parser.title = text
			}
			if parser.title == "" {
				parser.title = text
			}
			parser.anchors = nil
			parser.header = nil
			continue
		}
		normalizedText := normalized(text)
		noise := false
		// These strings identify source footers and explanatory notes, not generated content.
		for _, marker := range []string{"este documento ha sido adquirido", "autorizacion previa", "requerido: valor", "modificado: considera", "une-en 12464-1:2022"} {
			if strings.Contains(normalizedText, marker) {
				noise = true
				break
			}
		}
		if noise {
			parser.current = nil
			continue
		}
		if parser.tableNumber == "" || len(line) == 0 {
			continue
		}
		first := line[0]
		ref := first.Text
		isRow := referencePattern.MatchString(ref) && strings.Split(ref, ".")[0] == parser.tableNumber
		if !isRow && parser.anchors == nil {
			parser.header = append(parser.header, line...)
			continue
		}
		if isRow && len(parser.header) > 0 {
			parser.anchors = headerAnchors(parser.header)
			parser.header = nil
		}
		if parser.anchors == nil {
			parser.current = nil
			continue
		}
		if isRow && first.BBoxPT[2] < parser.anchors["Em_required_lx"] {
			row, exists := parser.rows[ref]
			if !exists {
				row = &standardRow{reference: ref, title: parser.title, page: number, values: map[string]any{}}
				parser.rows[ref] = row
				parser.order = append(parser.order, ref)
			}
			parser.current = row
			line = line[1:]
		}
		if parser.current == nil {
			continue
		}
		parser.cells(line)
	}
}

func (parser *standardParser) cells(line []Word) {
	row := parser.current
	start, end := parser.anchors["Em_required_lx"]-30, parser.anchors["Em_ceiling_lx"]+20
	numeric := map[string][]string{}
	for _, cell := range line {
		x := wordCenter(cell)
		if x < start {
			row.area = append(row.area, cell.Text)
			continue
		}
		if x > end {
			row.notes = append(row.notes, cell.Text)
			continue
		}
		if !numberPattern.MatchString(cell.Text) {
			continue
		}
		nearest := columns[0]
		for _, column := range columns[1:] {
			if math.Abs(parser.anchors[column]-x) < math.Abs(parser.anchors[nearest]-x) {
				nearest = column
			}
		}
		numeric[nearest] = append(numeric[nearest], cell.Text)
	}
	for column, parts := range numeric {
		text := strings.Join(parts, " ")
		if !numberPattern.MatchString(text) {
			row.conflict = true
			continue
		}
		var value any
		if text != "–" && text != "—" && text != "-" {
			parsed, err := strconv.ParseFloat(strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(text, " ", ""), "\u00a0", ""), ",", "."), 64)
			if err != nil {
				row.conflict = true
				continue
			}
			value = parsed
		}
		if previous, ok := row.values[column]; ok {
			if previous != value {
				row.conflict = true
			}
		} else {
			row.values[column] = value
		}
	}
}

func (parser *standardParser) finish(path, digest string) map[string]map[string]any {
	result := map[string]map[string]any{}
	for _, ref := range parser.order {
		row := parser.rows[ref]
		out := map[string]any{"reference": ref, "source_table": row.title, "pdf_page": row.page, "source_area_type": strings.Join(row.area, " "), "pdf_path": path, "sha256": digest, "citation": fmt.Sprintf("UNE-EN 12464-1:2022, Table %s, row %s, PDF page %d", strings.Split(ref, ".")[0], ref, row.page)}
		if len(row.notes) > 0 {
			out["source_specific_requirements"] = strings.Join(row.notes, " ")
		}
		var subrows []string
		for _, candidate := range parser.order {
			if strings.HasPrefix(candidate, ref+".") {
				subrows = append(subrows, candidate)
			}
		}
		if len(row.values) == 0 && len(subrows) > 0 {
			out["error"] = "This is a group heading without requirement values. Use one of its rows: " + strings.Join(subrows, ", ") + "."
		} else if row.conflict || len(row.values) != len(columns) {
			out["error"] = "Not all columns in this standard row could be read reliably; some PDF cells may be empty. Inspect the cited row in your PDF before using any requirements."
		} else {
			for column, value := range row.values {
				out[column] = value
			}
		}
		result[ref] = out
	}
	return result
}

func standardRows(ctx context.Context, root, path string) (map[string]map[string]any, error) {
	path, err := standardPath(root, path)
	if err != nil {
		return nil, err
	}
	path, data, digest, err := source(root, path)
	if err != nil {
		return nil, err
	}
	cachePath := filepath.Join(root, "cache", "standards", digest+"-v1.json")
	if data, err := os.ReadFile(cachePath); err == nil {
		var cache standardCache
		if json.Unmarshal(data, &cache) == nil && cache.Version == 1 && cache.SHA256 == digest && len(cache.Rows) > 0 {
			for _, row := range cache.Rows {
				row["pdf_path"] = path
			}
			return cache.Rows, ctx.Err()
		}
	}
	p, err := instance(ctx)
	if err != nil {
		return nil, err
	}
	defer p.Close()
	doc, count, err := openDocument(p, data)
	if err != nil {
		return nil, err
	}
	defer p.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc})
	parser := standardParser{rows: map[string]*standardRow{}}
	for index := range count {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		page := requests.Page{ByIndex: &requests.PageByIndex{Document: doc, Index: index}}
		g, err := geometry(p, page)
		if err != nil {
			return nil, err
		}
		words, err := pageWords(ctx, p, page, g, [4]float64{0, 0, g.width, g.height}, 3)
		if err != nil {
			return nil, err
		}
		parser.page(index+1, words)
	}
	rows := parser.finish(path, digest)
	if len(rows) == 0 {
		return nil, errors.New("no supported standard table rows were read from this PDF; check the PDF edition and whether its table text is extractable")
	}
	encoded, err := json.Marshal(standardCache{Version: 1, SHA256: digest, Rows: rows})
	if err != nil {
		return nil, err
	}
	if err = atomicWrite(cachePath, encoded); err != nil {
		return nil, fmt.Errorf("write standard PDF cache: %w", err)
	}
	return rows, nil
}

func Requirements(ctx context.Context, root, reference, pdfPath string) (map[string]any, error) {
	ref := strings.ReplaceAll(strings.TrimSpace(reference), ",", ".")
	if ref == "" {
		return nil, errors.New("standard reference must not be empty")
	}
	rows, err := standardRows(ctx, root, pdfPath)
	if err != nil {
		return nil, err
	}
	if row, ok := rows[ref]; ok {
		return row, nil
	}
	return map[string]any{"reference": ref, "error": fmt.Sprintf("Standard reference %s was not found in the PDF tables. Check the row reference and PDF edition.", ref)}, nil
}

func Search(ctx context.Context, root, query, pdfPath string, offset, limit int) (map[string]any, error) {
	if offset < 0 || limit < 1 || limit > 100 {
		return nil, errors.New("offset must be nonnegative and limit must be between 1 and 100")
	}
	rows, err := standardRows(ctx, root, pdfPath)
	if err != nil {
		return nil, err
	}
	terms := strings.Fields(normalized(query))
	refs := make([]string, 0, len(rows))
	for ref := range rows {
		refs = append(refs, ref)
	}
	sort.Slice(refs, func(i, j int) bool { return referenceLess(refs[i], refs[j]) })
	matches := make([]map[string]any, 0)
	for _, ref := range refs {
		row := rows[ref]
		haystack := normalized(fmt.Sprint(row["source_area_type"], " ", row["source_table"]))
		match := true
		for _, term := range terms {
			if !strings.Contains(haystack, term) {
				match = false
				break
			}
		}
		if match {
			matches = append(matches, map[string]any{"reference": ref, "source_table": row["source_table"], "source_area_type": row["source_area_type"], "pdf_page": row["pdf_page"], "citation": row["citation"]})
		}
	}
	total := len(matches)
	start := min(offset, total)
	end := start + min(limit, total-start)
	var next any
	if end < total {
		next = end
	}
	return map[string]any{"rows": matches[start:end], "total": total, "next_offset": next}, nil
}

func referenceLess(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range min(len(x), len(y)) {
		xi, _ := strconv.Atoi(x[i])
		yi, _ := strconv.Atoi(y[i])
		if xi != yi {
			return xi < yi
		}
	}
	return len(x) < len(y)
}
