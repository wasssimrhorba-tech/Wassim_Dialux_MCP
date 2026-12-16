// Command notices writes notices.txt in the staged Windows launcher module.
// Use the same build environment and tags as the release executable.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

type source struct {
	root string
	dirs map[string]bool
}

func main() {
	log.SetFlags(0)
	// Scope the inventory to the launcher, excluding tests and build tools.
	cmd := exec.Command("go", "list", "-mod=readonly", "-deps", "-json=Dir,Module,Standard", ".")
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		log.Fatal(err)
	}
	goRoot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		log.Fatal(err)
	}
	components := map[string]*source{}
	packages := json.NewDecoder(bytes.NewReader(data))
	for {
		var pkg struct {
			Dir      string
			Standard bool
			Module   *struct {
				Main               bool
				Path, Version, Dir string
				Replace            json.RawMessage
			}
		}
		if err := packages.Decode(&pkg); err == io.EOF {
			break
		} else if err != nil {
			log.Fatal(err)
		}
		name, root := "Go "+strings.TrimPrefix(runtime.Version(), "go"), strings.TrimSpace(string(goRoot))
		if !pkg.Standard {
			m := pkg.Module
			if m == nil || len(m.Replace) != 0 {
				log.Fatalf("Cannot identify release module for %s", pkg.Dir)
			}
			if m.Main {
				continue
			}
			name, root = m.Path+" "+m.Version, m.Dir
		}
		dir, err := filepath.Rel(root, pkg.Dir)
		if err != nil || !filepath.IsLocal(dir) {
			log.Fatalf("Invalid package path for %s", name)
		}
		if components[name] == nil {
			components[name] = &source{root: root, dirs: map[string]bool{}}
		}
		// A subtree can carry its own license, e.g. go-openapi/runtime/middleware/denco.
		dirs := components[name].dirs
		for !dirs[dir] {
			dirs[dir] = true
			dir = filepath.Dir(dir)
		}
	}

	var out bytes.Buffer
	out.WriteString("Wassim_Dialux_MCP Windows verification launcher\nThird-party licenses and notices\n")
	for _, name := range slices.Sorted(maps.Keys(components)) {
		part := components[name]
		fmt.Fprintf(&out, "\n%s\n%s\n", strings.Repeat("=", 72), name)
		licensed := false
		for _, dir := range slices.Sorted(maps.Keys(part.dirs)) {
			files, err := os.ReadDir(filepath.Join(part.root, dir))
			if err != nil {
				log.Fatal(err)
			}
			for _, f := range files {
				if !f.Type().IsRegular() {
					continue
				}
				base := strings.ToUpper(f.Name())
				switch filepath.Ext(base) {
				case ".TXT", ".MD":
					base = strings.TrimSuffix(base, filepath.Ext(base))
				}
				switch base {
				case "LICENSE", "LICENCE", "COPYING":
					licensed = licensed || dir == "."
				case "NOTICE", "COPYRIGHT", "PATENTS":
				default:
					continue
				}
				rel := filepath.Join(dir, f.Name())
				text, err := os.ReadFile(filepath.Join(part.root, rel))
				if err != nil {
					log.Fatal(err)
				}
				fmt.Fprintf(&out, "\n%s\n\n%s\n", filepath.ToSlash(rel),
					strings.TrimRight(strings.ReplaceAll(string(text), "\r\n", "\n"), "\n"))
			}
		}
		if !licensed {
			log.Fatalf("Missing license for %s", name)
		}
	}
	if err := os.WriteFile("notices.txt", out.Bytes(), 0644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Wrote notices.txt for Go and %d third-party modules\n", len(components)-1)
}
