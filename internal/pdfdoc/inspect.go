package pdfdoc

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/klippa-app/go-pdfium/requests"
)

type InspectInput struct {
	Path   string    `json:"path" jsonschema:"Local PDF file path; relative paths resolve against project-root. Maximum 100 MiB"`
	Page   *int      `json:"page,omitempty" jsonschema:"One-based page number; defaults to 1"`
	DPI    *int      `json:"dpi,omitempty" jsonschema:"Rendering resolution from 1 to 300; defaults to 144"`
	CropPT []float64 `json:"crop_pt,omitempty" jsonschema:"Optional [x0,top,x1,bottom] crop in PDF points from the rotated visible page top-left"`
}

type Word struct {
	Text    string     `json:"text"`
	BBoxPT  [4]float64 `json:"bbox_pt"`
	Upright bool       `json:"upright"`
}

type Result struct {
	Path             string     `json:"path"`
	SHA256           string     `json:"sha256"`
	PageCount        int        `json:"page_count"`
	Page             int        `json:"page"`
	PageWidthPT      float64    `json:"page_width_pt"`
	PageHeightPT     float64    `json:"page_height_pt"`
	CropPT           [4]float64 `json:"crop_pt"`
	DPI              int        `json:"dpi"`
	ImagePath        string     `json:"image_path"`
	ImageWidthPX     int        `json:"image_width_px"`
	ImageHeightPX    int        `json:"image_height_px"`
	SourceText       string     `json:"source_text"`
	Words            []Word     `json:"words"`
	HasRotatedText   bool       `json:"has_rotated_text"`
	TextTruncated    bool       `json:"text_truncated"`
	OCRRequired      bool       `json:"ocr_required"`
	GeometryInferred bool       `json:"geometry_inferred"`
	Warnings         []string   `json:"warnings"`
}

func pixels(width, height float64, dpi int) (int, int, error) {
	w, h := math.Ceil(width*float64(dpi)/72), math.Ceil(height*float64(dpi)/72)
	if !finite(w) || !finite(h) || w < 1 || h < 1 || w > 8192 || h > 8192 || w*h > 16000000 {
		return 0, 0, errors.New("PDF rendering exceeds 8192 pixels per side or 16000000 pixels; lower dpi")
	}
	return int(w), int(h), nil
}

func Inspect(ctx context.Context, root string, in InspectInput) (Result, error) {
	var out Result
	page, dpi := 1, 144
	if in.Page != nil {
		page = *in.Page
	}
	if in.DPI != nil {
		dpi = *in.DPI
	}
	if page < 1 || dpi < 1 || dpi > 300 {
		return out, errors.New("page must be at least 1 and dpi must be between 1 and 300")
	}
	if in.CropPT != nil {
		if len(in.CropPT) != 4 {
			return out, errors.New("crop_pt must contain [x0,top,x1,bottom]")
		}
		for _, v := range in.CropPT {
			if !finite(v) || v < 0 {
				return out, errors.New("crop_pt coordinates must be finite and nonnegative")
			}
		}
		if in.CropPT[0] >= in.CropPT[2] || in.CropPT[1] >= in.CropPT[3] {
			return out, errors.New("crop_pt must have positive width and height")
		}
	}
	path, data, digest, err := source(root, in.Path)
	if err != nil {
		return out, err
	}
	p, err := instance(ctx)
	if err != nil {
		return out, err
	}
	defer p.Close()
	document, count, err := openDocument(p, data)
	if err != nil {
		return out, err
	}
	defer p.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: document})
	if page > count {
		return out, fmt.Errorf("page must be between 1 and %d; this PDF has %d pages", count, count)
	}
	selected := requests.Page{ByIndex: &requests.PageByIndex{Document: document, Index: page - 1}}
	g, err := geometry(p, selected)
	if err != nil {
		return out, err
	}
	crop := [4]float64{0, 0, g.width, g.height}
	if in.CropPT != nil {
		copy(crop[:], in.CropPT)
	}
	if crop[2] > g.width || crop[3] > g.height {
		return out, fmt.Errorf("crop_pt must stay inside the rotated visible page: %g by %g PDF points", g.width, g.height)
	}
	if _, _, err = pixels(g.width, g.height, dpi); err != nil {
		return out, err
	}
	if _, _, err = pixels(crop[2]-crop[0], crop[3]-crop[1], dpi); err != nil {
		return out, err
	}
	words, err := pageWords(ctx, p, selected, g, crop, 3)
	if err != nil {
		return out, err
	}
	out = Result{Path: path, SHA256: digest, PageCount: count, Page: page, PageWidthPT: g.width, PageHeightPT: g.height, CropPT: crop, DPI: dpi, Words: words}
	out.Warnings = []string{"Source text is unverified: compare it with the rendered PNG. Rotated dimension labels can extract backwards (for example, visible 1665 may extract as 5661). Do not treat extracted numbers as verified measurements. PDF points describe page coordinates; no physical units, drawing scale, dimensions, rooms or architectural geometry have been inferred."}
	var text strings.Builder
	for i, w := range words {
		if i > 0 {
			previous := words[i-1]
			sameLine := math.Min(previous.BBoxPT[3], w.BBoxPT[3]) > math.Max(previous.BBoxPT[1], w.BBoxPT[1])
			if !previous.Upright && !w.Upright {
				sameLine = math.Min(previous.BBoxPT[2], w.BBoxPT[2]) > math.Max(previous.BBoxPT[0], w.BBoxPT[0])
			}
			if !sameLine {
				text.WriteByte('\n')
			} else {
				text.WriteByte(' ')
			}
		}
		text.WriteString(w.Text)
		out.HasRotatedText = out.HasRotatedText || !w.Upright
	}
	out.SourceText = text.String()
	out.OCRRequired = len(words) == 0
	if out.HasRotatedText {
		out.Warnings = append(out.Warnings, "The selected area contains rotated text; verify its reading direction visually.")
	}
	if len(words) > 2000 {
		out.Words = words[:2000]
		out.TextTruncated = true
	}
	if utf8.RuneCountInString(out.SourceText) > 50000 {
		out.SourceText = string([]rune(out.SourceText)[:50000])
		out.TextTruncated = true
	}
	if out.TextTruncated {
		out.Warnings = append(out.Warnings, "Source text or words were truncated to 50000 characters and 2000 words.")
	}
	if out.OCRRequired {
		out.Warnings = append(out.Warnings, "No extractable text was found in the selected area. OCR or visual reading is required; OCR was not run.")
	}
	identity, _ := json.Marshal([]any{2, page, dpi, crop})
	key := sha256.Sum256(identity)
	out.ImagePath, err = filepath.Abs(filepath.Join(root, "cache", "pdf", fmt.Sprintf("%s-p%d-%x.png", digest, page, key[:10])))
	if err != nil {
		return Result{}, err
	}
	cached, err := os.ReadFile(out.ImagePath)
	if err == nil {
		w, h, err := validatePNG(cached)
		if err != nil {
			return Result{}, fmt.Errorf("cached PDF image is invalid; remove it and retry: %w", err)
		}
		out.ImageWidthPX, out.ImageHeightPX = w, h
		return out, ctx.Err()
	}
	if !errors.Is(err, os.ErrNotExist) {
		return Result{}, err
	}
	if err = ctx.Err(); err != nil {
		return Result{}, err
	}
	rendered, err := p.RenderPageInDPI(&requests.RenderPageInDPI{Page: selected, DPI: dpi})
	if err != nil {
		return Result{}, fmt.Errorf("render PDF page: %w", err)
	}
	defer rendered.Cleanup()
	full := rendered.Result.Image
	if full == nil {
		return Result{}, errors.New("PDFium returned no page image")
	}
	bounds := full.Bounds()
	if bounds.Dx() < 1 || bounds.Dy() < 1 || bounds.Dx() > 8192 || bounds.Dy() > 8192 || int64(bounds.Dx())*int64(bounds.Dy()) > 16000000 {
		return Result{}, errors.New("rendered PDF image exceeds pixel limits; lower dpi")
	}
	// Crop the same rasterized visible page so fractional coordinates preserve the drawing's pixels.
	x0, y0 := int(math.Floor(crop[0]/g.width*float64(bounds.Dx()))), int(math.Floor(crop[1]/g.height*float64(bounds.Dy())))
	x1, y1 := int(math.Ceil(crop[2]/g.width*float64(bounds.Dx()))), int(math.Ceil(crop[3]/g.height*float64(bounds.Dy())))
	rectangle := image.Rect(x0+bounds.Min.X, y0+bounds.Min.Y, x1+bounds.Min.X, y1+bounds.Min.Y).Intersect(bounds)
	imageOut := full
	if rectangle != bounds {
		imageOut = image.NewRGBA(image.Rect(0, 0, rectangle.Dx(), rectangle.Dy()))
		draw.Draw(imageOut, imageOut.Bounds(), full, rectangle.Min, draw.Src)
	}
	var encoded bytes.Buffer
	if err = png.Encode(&encoded, imageOut); err != nil {
		return Result{}, err
	}
	out.ImageWidthPX, out.ImageHeightPX, err = validatePNG(encoded.Bytes())
	if err != nil {
		return Result{}, err
	}
	if err = ctx.Err(); err != nil {
		return Result{}, err
	}
	if err = atomicWrite(out.ImagePath, encoded.Bytes()); err != nil {
		return Result{}, fmt.Errorf("write PDF image cache: %w", err)
	}
	return out, nil
}

func validatePNG(data []byte) (int, int, error) {
	if len(data) == 0 || len(data) > 8<<20 {
		return 0, 0, errors.New("rendered PNG exceeds 8 MiB; lower dpi or select a smaller crop_pt")
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, err
	}
	if config.Width < 1 || config.Height < 1 || config.Width > 8192 || config.Height > 8192 || int64(config.Width)*int64(config.Height) > 16000000 {
		return 0, 0, errors.New("PNG exceeds pixel limits")
	}
	if _, err = png.Decode(bytes.NewReader(data)); err != nil {
		return 0, 0, err
	}
	return config.Width, config.Height, nil
}
