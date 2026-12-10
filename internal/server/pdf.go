package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/FaintGhost/go-dialux-mcp/internal/pdfdoc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func addPDFTool(s *mcp.Server, cfg Config) {
	no := false
	mcp.AddTool(s, &mcp.Tool{
		Name:        "dialux_inspect_pdf",
		Description: "Render a local PDF page or crop as a PNG with Go and embedded PDFium. Return original text, word boxes, rotation warnings and SHA-256 provenance. Writes its image cache. Does not infer room geometry, scale or dimensions. Inspect the image before using extracted numbers. No OCR is performed.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: &no, IdempotentHint: true, OpenWorldHint: &no},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in pdfdoc.InspectInput) (*mcp.CallToolResult, pdfdoc.Result, error) {
		out, err := pdfdoc.Inspect(ctx, cfg.Root, in)
		if err != nil {
			return nil, out, err
		}
		image, err := readPDFImage(cfg.Root, out)
		if err != nil {
			return nil, out, err
		}
		metadata, err := json.Marshal(out)
		if err != nil {
			return nil, out, err
		}
		return &mcp.CallToolResult{Content: []mcp.Content{
			&mcp.TextContent{Text: string(metadata)},
			&mcp.ImageContent{Data: image, MIMEType: "image/png"},
		}}, out, nil
	})
}

func readPDFImage(root string, out pdfdoc.Result) ([]byte, error) {
	cache, err := filepath.EvalSymlinks(filepath.Join(root, "cache", "pdf"))
	if err != nil {
		return nil, err
	}
	cache, err = filepath.Abs(cache)
	if err != nil {
		return nil, err
	}
	path := out.ImagePath
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(cache, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return nil, errors.New("PDF image must be inside the project cache/pdf directory")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > 8<<20 {
		return nil, errors.New("PDF image must be a regular PNG no larger than 8 MiB")
	}
	image, err := io.ReadAll(io.LimitReader(file, (8<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(image) > 8<<20 {
		return nil, errors.New("PDF image exceeds 8 MiB")
	}
	config, err := png.DecodeConfig(bytes.NewReader(image))
	if err != nil {
		return nil, fmt.Errorf("cached PDF image is not a valid PNG: %w", err)
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > 8192 || config.Height > 8192 || int64(config.Width)*int64(config.Height) > 16000000 {
		return nil, errors.New("PDF image exceeds 8192 pixels per side or 16 million pixels")
	}
	if config.Width != out.ImageWidthPX || config.Height != out.ImageHeightPX {
		return nil, errors.New("PDF image dimensions do not match document metadata")
	}
	return image, nil
}
