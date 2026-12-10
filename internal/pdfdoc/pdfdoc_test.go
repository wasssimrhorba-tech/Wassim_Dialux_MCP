package pdfdoc

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func integer(v int) *int { return &v }

func TestSuppliedDrawingInspection(t *testing.T) {
	path, err := filepath.Abs(filepath.Join("..", "..", "开孔尺寸图.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		t.Skip("The supplied source drawing is not installed.")
	}
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	full, err := Inspect(context.Background(), root, InspectInput{Path: path, DPI: integer(72)})
	if err != nil {
		t.Fatal(err)
	}
	if full.Page != 1 || full.PageCount < 1 || full.GeometryInferred || !full.HasRotatedText || full.OCRRequired || len(full.Words) == 0 {
		t.Fatalf("invalid drawing metadata: %+v", full)
	}
	sum := sha256.Sum256(data)
	if full.SHA256 != fmt.Sprintf("%x", sum) {
		t.Fatal("source SHA-256 mismatch")
	}
	imageData, err := os.ReadFile(full.ImagePath)
	if err != nil {
		t.Fatal(err)
	}
	picture, err := png.Decode(bytes.NewReader(imageData))
	if err != nil {
		t.Fatal(err)
	}
	if picture.Bounds().Dx() != full.ImageWidthPX || picture.Bounds().Dy() != full.ImageHeightPX {
		t.Fatal("PNG dimensions disagree with metadata")
	}
	if math.Abs(float64(full.ImageWidthPX)-full.PageWidthPT) > 1 || math.Abs(float64(full.ImageHeightPX)-full.PageHeightPT) > 1 {
		t.Fatal("page-to-raster scale is wrong")
	}
	before, err := os.Stat(full.ImagePath)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Inspect(context.Background(), root, InspectInput{Path: path, DPI: integer(72)})
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(full.ImagePath)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(full, again) || !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("identical inspection did not reuse the deterministic cache")
	}
	crop := []float64{300.25, 350.25, 380.75, 420.75}
	selected, err := Inspect(context.Background(), root, InspectInput{Path: path, DPI: integer(72), CropPT: crop})
	if err != nil {
		t.Fatal(err)
	}
	if len(selected.Words) != 1 || selected.Words[0].Text != "T1" {
		t.Fatalf("drawing crop must contain the original T1 label: %+v", selected.Words)
	}
	if selected.ImagePath == full.ImagePath || selected.PageWidthPT != full.PageWidthPT {
		t.Fatal("crop identity or page coordinates were lost")
	}
	for _, word := range selected.Words {
		for i := range 2 {
			if word.BBoxPT[i] < crop[i] || word.BBoxPT[i+2] > crop[i+2] {
				t.Fatal("word box is outside the selected crop")
			}
		}
	}
	sourceAfter, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, sourceAfter) {
		t.Fatal("source PDF was modified")
	}
}

// A minimal PDF writer gives regression inputs without Python or host PDF executables.
func writePDF(t *testing.T, root string, streams []string, rotations []int) string {
	t.Helper()
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", "", "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"}
	var kids []string
	for i, stream := range streams {
		pageID := len(objects) + 1
		contentID := pageID + 1
		rotation := 0
		if i < len(rotations) {
			rotation = rotations[i]
		}
		kids = append(kids, fmt.Sprintf("%d 0 R", pageID))
		objects = append(objects, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 900 700] /Rotate %d /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>", rotation, contentID), fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream))
	}
	objects[1] = fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", len(kids), strings.Join(kids, " "))
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	offsets := []int{0}
	for i, object := range objects {
		offsets = append(offsets, pdf.Len())
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n", len(offsets))
	for _, offset := range offsets[1:] {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xref)
	path := filepath.Join(root, "source.pdf")
	if err := os.WriteFile(path, pdf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPageRotationBoundsAndBlankCrop(t *testing.T) {
	root := t.TempDir()
	path := writePDF(t, root, []string{"BT /F1 12 Tf 1 0 0 1 50 600 Tm (Source label) Tj ET", "BT /F1 12 Tf 1 0 0 1 50 600 Tm (Source label) Tj ET"}, []int{0, 90})
	first, err := Inspect(context.Background(), root, InspectInput{Path: path, DPI: integer(72)})
	if err != nil {
		t.Fatal(err)
	}
	second, err := Inspect(context.Background(), root, InspectInput{Path: path, Page: integer(2), DPI: integer(72)})
	if err != nil {
		t.Fatal(err)
	}
	if second.PageCount != 2 || second.PageWidthPT != first.PageHeightPT || second.PageHeightPT != first.PageWidthPT || !second.HasRotatedText {
		t.Fatalf("rotation metadata is wrong: %+v", second)
	}
	if !strings.Contains(first.SourceText, "Source label") || !strings.Contains(second.SourceText, "Source label") {
		t.Fatal("selected-page source text was lost")
	}
	for _, word := range second.Words {
		if word.BBoxPT[0] < 0 || word.BBoxPT[1] < 0 || word.BBoxPT[2] > second.PageWidthPT || word.BBoxPT[3] > second.PageHeightPT {
			t.Fatal("rotated word lies outside the rotated visible page")
		}
	}
	blank, err := Inspect(context.Background(), root, InspectInput{Path: path, DPI: integer(72), CropPT: []float64{800, 600, 850, 650}})
	if err != nil {
		t.Fatal(err)
	}
	if !blank.OCRRequired || len(blank.Words) != 0 || blank.SourceText != "" {
		t.Fatal("blank crop must explicitly require OCR or visual reading")
	}
	for _, input := range []InspectInput{{Path: path, Page: integer(3)}, {Path: path, CropPT: []float64{0, 0, 901, 10}}, {Path: path, DPI: integer(301)}, {Path: path, CropPT: []float64{0, 0, math.NaN(), 10}}} {
		if _, err := Inspect(context.Background(), root, input); err == nil {
			t.Fatalf("accepted invalid or excessive request: %+v", input)
		}
	}
	if _, _, err := pixels(9000, 700, 72); err == nil {
		t.Fatal("oversized page bypassed pixel limits")
	}
}

func testWord(text string, x, y float64) Word {
	return Word{Text: text, BBoxPT: [4]float64{x, y, x + float64(len(text))*3, y + 8}, Upright: true}
}
func tableHeader(y, shift float64) []Word {
	return []Word{testWord("required", 260+shift, y), testWord("modified", 320+shift, y), testWord("Uo", 390+shift, y), testWord("Ra", 430+shift, y), testWord("RUGL", 470+shift, y), testWord("lx", 530+shift, y), testWord("lx", 590+shift, y), testWord("lx", 650+shift, y)}
}
func tableRow(ref string, y, shift float64, values []string) []Word {
	row := []Word{testWord(ref, 20, y), testWord("Source activity", 70, y)}
	x := []float64{270, 330, 390, 430, 475, 530, 590, 650}
	for i, value := range values {
		if value != "" {
			row = append(row, testWord(value, x[i]+shift, y))
		}
	}
	return row
}

func TestDynamicTableAnchorsThousandsContinuationAndMissingCells(t *testing.T) {
	// Artificial parser cells exercise geometry; these are not normative requirements.
	parser := standardParser{rows: map[string]*standardRow{}}
	words := []Word{testWord("Table 88 - Source activities", 20, 10)}
	words = append(words, tableHeader(30, 0)...)
	words = append(words, tableRow("88.1", 60, 0, []string{"100", "1 000", "0,6", "80", "19", "100", "100", "-"})...)
	words = append(words, testWord("continued source description", 70, 73))
	words = append(words, testWord("Table 89 - Other source activities", 20, 100))
	words = append(words, tableHeader(120, 46)...)
	words = append(words, tableRow("89.1", 150, 46, []string{"200", "1000", "0,4", "90", "22", "150", "150", "75"})...)
	words = append(words, tableRow("89.2", 170, 46, []string{"200", "300", "0,4", "80", "25", "75", "75", ""})...)
	words = append(words, tableRow("89.3", 190, 46, nil)...)
	parser.page(1, words)
	continuation := tableHeader(30, 10)
	continuation = append(continuation, tableRow("89.4", 60, 10, []string{"300", "500", "0,5", "80", "19", "100", "100", "50"})...)
	continuation = append(continuation, tableRow("89.3.1", 90, 10, []string{"100", "300", "0,4", "80", "25", "75", "75", "50"})...)
	parser.page(2, continuation)
	result := parser.finish("source.pdf", "source-digest")
	if result["88.1"]["Em_modified_lx"] != float64(1000) || result["88.1"]["Em_ceiling_lx"] != nil || result["88.1"]["error"] != nil {
		t.Fatalf("thousands or explicit dash were misread: %+v", result["88.1"])
	}
	if !strings.Contains(result["88.1"]["source_area_type"].(string), "continued source description") {
		t.Fatal("row continuation was lost")
	}
	if result["89.1"]["Ra"] != float64(90) || result["89.1"]["Em_modified_lx"] != float64(1000) {
		t.Fatalf("second-table anchors were not reset: %+v", result["89.1"])
	}
	if result["89.2"]["error"] == nil || result["89.2"]["Em_required_lx"] != nil {
		t.Fatal("an incomplete row exposed partial requirements")
	}
	if result["89.4"]["pdf_page"] != 2 || result["89.4"]["Uo"] != 0.5 {
		t.Fatalf("continuation-page header was not reread: %+v", result["89.4"])
	}
	if message, ok := result["89.3"]["error"].(string); !ok || !strings.Contains(message, "89.3.1") {
		t.Fatal("group heading did not identify its usable subrow")
	}
	if !strings.Contains(result["89.4"]["citation"].(string), "row 89.4, PDF page 2") {
		t.Fatal("row citation is incomplete")
	}
}

func TestStandardPDFExtractionDiscoveryAndPagination(t *testing.T) {
	root := t.TempDir()
	var stream strings.Builder
	put := func(text string, x, y float64) {
		fmt.Fprintf(&stream, "BT /F1 8 Tf 1 0 0 1 %g %g Tm (%s) Tj ET\n", x, 700-y, text)
	}
	words := []Word{testWord("Table 88 - Source activities", 20, 10)}
	words = append(words, tableHeader(30, 0)...)
	words = append(words, tableRow("88.1", 60, 0, []string{"100", "1000", "0.6", "80", "19", "100", "100", "-"})...)
	words = append(words, tableRow("88.2", 80, 0, []string{"200", "300", "0.4", "80", "25", "75", "75", "50"})...)
	for _, word := range words {
		put(word.Text, word.BBoxPT[0], word.BBoxPT[1])
	}
	path := writePDF(t, root, []string{stream.String()}, nil)
	dir := filepath.Join(root, "material", "standards")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, filepath.Join(dir, "standard.PDF")); err != nil {
		t.Fatal(err)
	}
	row, err := Requirements(context.Background(), root, "88,1", "")
	if err != nil {
		t.Fatal(err)
	}
	if row["error"] != nil || row["Em_modified_lx"] != float64(1000) {
		t.Fatalf("real PDF extraction did not preserve limits: %+v", row)
	}
	search, err := Search(context.Background(), root, "source activity", "", 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if search["total"] != 2 || search["next_offset"] != 1 || len(search["rows"].([]map[string]any)) != 1 {
		t.Fatalf("search pagination is wrong: %+v", search)
	}
	tail, err := Search(context.Background(), root, "source activity", "", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if tail["next_offset"] != nil {
		t.Fatal("final search page has a continuation")
	}
	missing, err := Requirements(context.Background(), root, "88.99", "")
	if err != nil {
		t.Fatal(err)
	}
	if missing["error"] == nil {
		t.Fatal("unknown reference acquired invented requirements")
	}
	if normalized("ENFERMERÍA") != "enfermeria" {
		t.Fatal("accent-insensitive source search is broken")
	}
}

func TestLicensedStandardExamReferences(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	path, err := standardPath(root, "")
	if err != nil {
		t.Skip("The licensed standard PDF is not installed in material/standards.")
	}
	// These are the same limited exam-row checks previously reviewed against the licensed PDF.
	expected := map[string][]any{
		"9.4":  {float64(200), float64(300), 0.4, float64(40), float64(25), float64(75), float64(75), float64(50)},
		"10.6": {float64(500), float64(750), 0.6, float64(80), float64(19), float64(150), float64(150), float64(100)},
		"34.7": {float64(200), float64(300), 0.4, float64(80), float64(25), float64(75), float64(75), float64(50)},
	}
	for reference, limits := range expected {
		row, err := Requirements(context.Background(), root, reference, path)
		if err != nil {
			t.Fatal(err)
		}
		if row["error"] != nil {
			t.Fatalf("%s: %v", reference, row["error"])
		}
		for i, column := range columns {
			if row[column] != limits[i] {
				t.Fatalf("%s %s: got %v, want %v", reference, column, row[column], limits[i])
			}
		}
	}
	row, err := Requirements(context.Background(), root, "34.7", path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(row["citation"].(string), "row 34.7, PDF page 62") {
		t.Fatal("the cited source page changed")
	}
}

func TestCorruptPDFAndCancellation(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "broken.pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.4\ninvalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(context.Background(), root, InspectInput{Path: path}); err == nil {
		t.Fatal("corrupt PDF was accepted")
	}
	valid := writePDF(t, root, []string{""}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Inspect(ctx, root, InspectInput{Path: valid}); err != context.Canceled {
		t.Fatalf("cancelled inspection: %v", err)
	}
}
