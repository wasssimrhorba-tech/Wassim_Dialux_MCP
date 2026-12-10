package pdfdoc

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"

	pdfium "github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
)

const maxPDFBytes = 100 << 20

var engine struct {
	once sync.Once
	pool pdfium.Pool
	err  error
}

// PDFium runs as embedded WebAssembly without access to the host filesystem.
func instance(ctx context.Context) (pdfium.Pdfium, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	engine.once.Do(func() {
		engine.pool, engine.err = webassembly.Init(webassembly.Config{
			MaxIdle: 1, MaxTotal: 1, FSConfig: wazero.NewFSConfig(), Stdout: io.Discard, Stderr: io.Discard,
		})
	})
	if engine.err != nil {
		return nil, fmt.Errorf("initialize embedded PDFium: %w", engine.err)
	}
	return engine.pool.GetInstanceWithContext(ctx)
}

func source(root, path string) (string, []byte, string, error) {
	if strings.TrimSpace(path) == "" {
		return "", nil, "", errors.New("PDF path must not be empty")
	}
	if !strings.EqualFold(filepath.Ext(path), ".pdf") {
		return "", nil, "", errors.New("file must have the .pdf extension")
	}
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", nil, "", err
		}
		path = filepath.Join(home, path[2:])
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return "", nil, "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", nil, "", fmt.Errorf("open PDF: %w", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", nil, "", err
	}
	if !info.Mode().IsRegular() || info.Size() > maxPDFBytes {
		return "", nil, "", errors.New("PDF must be a regular file no larger than 100 MiB")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxPDFBytes+1))
	if err != nil {
		return "", nil, "", err
	}
	if len(data) > maxPDFBytes {
		return "", nil, "", errors.New("PDF exceeds the 100 MiB file size limit")
	}
	sum := sha256.Sum256(data)
	return path, data, fmt.Sprintf("%x", sum), nil
}

func openDocument(p pdfium.Pdfium, data []byte) (references.FPDF_DOCUMENT, int, error) {
	doc, err := p.OpenDocument(&requests.OpenDocument{File: &data})
	if err != nil {
		return "", 0, fmt.Errorf("PDF could not be parsed; supply a valid, unencrypted PDF: %w", err)
	}
	revision, err := p.FPDF_GetSecurityHandlerRevision(&requests.FPDF_GetSecurityHandlerRevision{Document: doc.Document})
	if err != nil || revision.SecurityHandlerRevision != -1 {
		p.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
		if err != nil {
			return "", 0, err
		}
		return "", 0, errors.New("encrypted PDFs are not supported; supply an unencrypted PDF copy")
	}
	count, err := p.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
	if err != nil || count.PageCount < 1 {
		p.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
		if err != nil {
			return "", 0, err
		}
		return "", 0, errors.New("PDF has no readable pages")
	}
	return doc.Document, count.PageCount, nil
}

type pageGeometry struct {
	left, bottom, right, top, width, height float64
	rotation                                int
}

func geometry(p pdfium.Pdfium, page requests.Page) (pageGeometry, error) {
	box, err := p.FPDF_GetPageBoundingBox(&requests.FPDF_GetPageBoundingBox{Page: page})
	if err != nil {
		return pageGeometry{}, err
	}
	rotation, err := p.FPDFPage_GetRotation(&requests.FPDFPage_GetRotation{Page: page})
	if err != nil {
		return pageGeometry{}, err
	}
	g := pageGeometry{left: float64(box.Rect.Left), bottom: float64(box.Rect.Bottom), right: float64(box.Rect.Right), top: float64(box.Rect.Top), rotation: int(rotation.PageRotation)}
	g.width, g.height = g.right-g.left, g.top-g.bottom
	if g.rotation%2 != 0 {
		g.width, g.height = g.height, g.width
	}
	if !finite(g.width) || !finite(g.height) || g.width <= 0 || g.height <= 0 {
		return g, errors.New("PDF page has invalid visible-page bounds")
	}
	return g, nil
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func (g pageGeometry) point(x, y float64) (float64, float64) {
	switch g.rotation {
	case 1:
		return y - g.bottom, x - g.left
	case 2:
		return g.right - x, y - g.bottom
	case 3:
		return g.top - y, g.right - x
	default:
		return x - g.left, g.top - y
	}
}

func (g pageGeometry) box(left, bottom, right, top float64) [4]float64 {
	x0, y0 := g.point(left, bottom)
	x1, y1 := g.point(right, top)
	return [4]float64{math.Min(x0, x1), math.Min(y0, y1), math.Max(x0, x1), math.Max(y0, y1)}
}

// Words retain PDF content order and use top-left coordinates of the rotated visible page.
func pageWords(ctx context.Context, p pdfium.Pdfium, page requests.Page, g pageGeometry, crop [4]float64, gap float64) ([]Word, error) {
	chars, err := p.GetPageTextStructured(&requests.GetPageTextStructured{Page: page, Mode: requests.GetPageTextStructuredModeChars})
	if err != nil {
		return nil, fmt.Errorf("extract PDF source text: %w", err)
	}
	words := make([]Word, 0)
	current := Word{}
	flush := func() {
		if current.Text != "" {
			words = append(words, current)
			current = Word{}
		}
	}
	for _, c := range chars.Chars {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if c == nil || c.Text == "" {
			continue
		}
		if strings.IndexFunc(c.Text, unicode.IsSpace) >= 0 {
			flush()
			continue
		}
		b := g.box(c.PointPosition.Left, c.PointPosition.Bottom, c.PointPosition.Right, c.PointPosition.Top)
		if !finite(b[0]) || !finite(b[1]) || !finite(b[2]) || !finite(b[3]) || b[2] <= crop[0] || b[0] >= crop[2] || b[3] <= crop[1] || b[1] >= crop[3] {
			flush()
			continue
		}
		b = [4]float64{math.Max(b[0], crop[0]), math.Max(b[1], crop[1]), math.Min(b[2], crop[2]), math.Min(b[3], crop[3])}
		angle := math.Remainder(c.Angle+float64(g.rotation)*math.Pi/2, 2*math.Pi)
		upright := math.Abs(angle) < 0.02
		if current.Text != "" {
			prev := current.BBoxPT
			sameLine := math.Min(prev[3], b[3])-math.Max(prev[1], b[1]) > 0 && b[0]-prev[2] <= gap && b[0] >= prev[0]-0.5
			if !upright {
				sameLine = math.Min(prev[2], b[2])-math.Max(prev[0], b[0]) > 0 && math.Min(math.Abs(b[1]-prev[3]), math.Abs(prev[1]-b[3])) <= gap
			}
			if upright != current.Upright || !sameLine {
				flush()
			}
		}
		if current.Text == "" {
			current = Word{Text: c.Text, BBoxPT: b, Upright: upright}
		} else {
			current.Text += c.Text
			current.BBoxPT = [4]float64{math.Min(current.BBoxPT[0], b[0]), math.Min(current.BBoxPT[1], b[1]), math.Max(current.BBoxPT[2], b[2]), math.Max(current.BBoxPT[3], b[3])}
		}
	}
	flush()
	return words, nil
}

func atomicWrite(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".pdf-*")
	if err != nil {
		return err
	}
	temporary := f.Name()
	defer os.Remove(temporary)
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(temporary, path); err != nil {
		// Another request may have published the same content-addressed cache file.
		if existing, readErr := os.ReadFile(path); readErr == nil && sha256.Sum256(existing) == sha256.Sum256(data) {
			return nil
		}
		return err
	}
	return nil
}
