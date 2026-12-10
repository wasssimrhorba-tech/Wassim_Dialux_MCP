package dxf

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

var conversionMu sync.Mutex

// DiscoverODA locates a user override, PATH installation, or normal platform install.
func DiscoverODA() (string, error) {
	if p := os.Getenv("ODA_FILE_CONVERTER"); p != "" {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, nil
		}
		return "", fmt.Errorf("ODA_FILE_CONVERTER does not name a readable executable: %s", p)
	}
	for _, name := range []string{"ODAFileConverter", "ODAFileConverter.exe"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}
	var candidates []string
	for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), `C:\Program Files`, `C:\Program Files (x86)`} {
		if base == "" {
			continue
		}
		matches, _ := filepath.Glob(filepath.Join(base, "ODA", "ODAFileConverter*", "ODAFileConverter.exe"))
		sort.Sort(sort.Reverse(sort.StringSlice(matches)))
		candidates = append(candidates, matches...)
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, nil
		}
	}
	return "", fmt.Errorf("ODA File Converter was not found; install it from https://www.opendesign.com/guestfiles/oda_file_converter or set ODA_FILE_CONVERTER to its executable")
}

// Convert returns DXF directly and caches DWG conversions by source content, never filename.
func Convert(ctx context.Context, root, path string) (string, error) {
	path = resolvePath(root, path)
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("drawing path is a directory: %s", path)
	}
	extension := strings.ToLower(filepath.Ext(path))
	if extension == ".dxf" {
		return path, nil
	}
	if extension != ".dwg" {
		return "", fmt.Errorf("only .dwg and .dxf drawings are supported, received %q", extension)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	_, err = io.Copy(hash, f)
	f.Close()
	if err != nil {
		return "", err
	}
	target := filepath.Join(root, "cache", "dxf", hex.EncodeToString(hash.Sum(nil))[:16]+".dxf")
	conversionMu.Lock()
	defer conversionMu.Unlock()
	if cached, err := os.Stat(target); err == nil && cached.Size() > 0 {
		return target, nil
	}
	executable, err := DiscoverODA()
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return "", err
	}
	staging, err := os.MkdirTemp(filepath.Dir(target), "oda-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(staging)
	inputDir, outputDir := filepath.Join(staging, "input"), filepath.Join(staging, "output")
	if err = os.MkdirAll(inputDir, 0755); err != nil {
		return "", err
	}
	if err = os.MkdirAll(outputDir, 0755); err != nil {
		return "", err
	}
	source, err := os.Open(path)
	if err != nil {
		return "", err
	}
	copyFile, err := os.Create(filepath.Join(inputDir, "drawing.dwg"))
	if err != nil {
		source.Close()
		return "", err
	}
	_, copyErr := io.Copy(copyFile, source)
	source.Close()
	closeErr := copyFile.Close()
	if copyErr != nil {
		return "", copyErr
	}
	if closeErr != nil {
		return "", closeErr
	}
	command := exec.CommandContext(ctx, executable, inputDir, outputDir, "ACAD2018", "DXF", "0", "1", "drawing.dwg")
	output, err := command.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("ODA conversion failed: %w: %s", err, strings.TrimSpace(string(output)))
	}
	converted := filepath.Join(outputDir, "drawing.dxf")
	if info, err := os.Stat(converted); err != nil || info.Size() == 0 {
		matches, _ := filepath.Glob(filepath.Join(outputDir, "*"))
		for _, p := range matches {
			if strings.EqualFold(filepath.Ext(p), ".dxf") {
				converted = p
				break
			}
		}
	}
	if info, err := os.Stat(converted); err != nil || info.Size() == 0 {
		return "", fmt.Errorf("ODA completed without producing a DXF: %s", strings.TrimSpace(string(output)))
	}
	if err = os.Rename(converted, target); err != nil {
		return "", fmt.Errorf("caching converted DXF: %w", err)
	}
	return target, nil
}
