package server

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/FaintGhost/go-dialux-mcp/internal/cad"
	"github.com/FaintGhost/go-dialux-mcp/internal/design"
	"github.com/FaintGhost/go-dialux-mcp/internal/desktop"
	"github.com/FaintGhost/go-dialux-mcp/internal/lighting"
	"github.com/FaintGhost/go-dialux-mcp/internal/pdfdoc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const instructions = `Assist lighting design with sourced geometry, task definitions, working planes, maintenance factors, reflectances, photometry and cited criteria. Never invent missing dimensions, standard limits or manufacturer data. Preserve every user-authorized hypothetical assumption; native calculation cannot turn assumptions into measured product data or establish compliance. Use original installed DIALux APIs for project operations, calculation, images and reports. The lumen method is an initial quantity estimate only. STF luminaires remain markers until real photometry is assigned; follow returned manual import limitations. One project is one building. Check actual calculation surfaces and native completion state before judging results. Missing evidence remains unknown. Generated interfaces, errors and instructions use English; original drawing/PDF/product text remains source evidence.`

type Config struct{ Root, DIALuxPath string }
type PathInput struct {
	Path string `json:"path" jsonschema:"Local file path; relative paths resolve against project-root"`
}
type Empty struct{}
type ReferenceInput struct {
	Reference string `json:"reference" jsonschema:"User-confirmed UNE-EN 12464-1:2022 table.row reference, for example 34.7"`
	PDFPath   string `json:"pdf_path,omitempty" jsonschema:"User-owned standard PDF; otherwise discover a PDF under material/standards"`
}
type SearchInput struct {
	Query   string `json:"query" jsonschema:"Search terms as written in the source standard; the tool does not select the applicable standard or row"`
	PDFPath string `json:"pdf_path,omitempty"`
	Offset  int    `json:"offset,omitempty"`
	Limit   int    `json:"limit,omitempty" jsonschema:"Page size from 1 to 100; defaults to 20"`
}
type CompareInput struct {
	PathA string `json:"path_a"`
	PathB string `json:"path_b"`
}
type ExportCheckInput struct {
	Path          string            `json:"path"`
	PDFPath       string            `json:"pdf_path,omitempty" jsonschema:"User-owned UNE-EN 12464-1:2022 PDF; otherwise discover under material/standards"`
	References    map[string]string `json:"references,omitempty" jsonschema:"User-confirmed room name to standard table.row mapping"`
	Criterion     string            `json:"criterion,omitempty" jsonschema:"required, modified, or both; defaults to required"`
	MarginalBandM *float64          `json:"marginal_band_m,omitempty" jsonschema:"Excluded marginal band explicitly required by the design or exercise, in meters; never infer"`
}

func native[In, Out any](s *mcp.Server, name, desc string, readonly bool, fn func(In) (Out, error)) {
	no := false
	destructive := !readonly
	mcp.AddTool(s, &mcp.Tool{Name: name, Description: desc, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: readonly, DestructiveHint: &destructive, OpenWorldHint: &no}}, func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		var zero Out
		if err := ctx.Err(); err != nil {
			return nil, zero, err
		}
		out, err := fn(in)
		return nil, out, err
	})
}

func New(cfg Config) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "dialux-mcp", Version: "1.0.0"}, &mcp.ServerOptions{Instructions: instructions + ` For live evo control use dialux_session_start, retain its actual PID, and use dialux_session_call to discover and call real registered native modules on the application's own dispatcher. Existing unhooked desktop processes are not attached or silently replaced. Use describe and exact parameter_types before invoking unfamiliar overloads; use original transactions for model mutations. Original asynchronous work must be inspected until its real native state completes. screenshot exports IView.MakeScreenshot unchanged; export_report uses original report templates and original PDF export availability checks. No UI Automation, mouse/keyboard input, substitute solver, custom heatmap, or custom report layout. dialux_prepare_native, dialux_read_native and dialux_render_native use isolated original-assembly hosts; their context is explicitly different from running_evo_process. Native failures stay errors with no fallback. For vertical-down luminaires use layout_path with a photometry list of manufacturer IES or LDT sources. Legacy paired IES inputs remain supported. For directional UGR, supply observer eye positions and a horizontal azimuth step. Distinguish calculated views from tabular glare.`})
	addPDFTool(s, cfg)
	addNativeRenderTool(s, cfg)
	addNativeSessionTools(s, cfg)
	addProjectSnapshot(s, cfg)
	addRoomProfile(s, cfg)
	addAutonomyTools(s)
	app := desktop.Desktop{Executable: cfg.DIALuxPath}
	resolve := func(p string) (string, error) {
		if strings.TrimSpace(p) == "" {
			return "", errors.New("file path must not be empty")
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(cfg.Root, p)
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return "", err
		}
		st, err := os.Stat(abs)
		if err != nil {
			return "", err
		}
		if !st.Mode().IsRegular() {
			return "", errors.New("path must point to a regular file")
		}
		return abs, nil
	}
	extension := func(path string, allowed ...string) error {
		for _, e := range allowed {
			if strings.EqualFold(filepath.Ext(path), e) {
				return nil
			}
		}
		return fmt.Errorf("file must have one of these extensions: %s", strings.Join(allowed, ", "))
	}
	native(s, "dialux_layout_luminaires", "Place a center-cell grid inside a room polygon. Returns actual count, spacing and coordinates; clipping and grid rounding can change the count. Does not calculate illuminance or UGR.", true, design.Layout)
	native(s, "dialux_create_stf", "Create one STF from explicit room, luminaire and column parameters; separate floors horizontally. Never infer physical inputs. Existing outputs require overwrite=true. Returns manual DIALux tasks.", false, func(in design.BuildingInput) (design.BuildingResult, error) {
		if strings.TrimSpace(in.OutputPath) == "" {
			return design.BuildingResult{}, errors.New("output_path must not be empty")
		}
		if !filepath.IsAbs(in.OutputPath) {
			in.OutputPath = filepath.Join(cfg.Root, in.OutputPath)
		}
		return design.WriteSTF(in)
	})
	native(s, "dialux_read_stf", "Read STF rooms, physical fields, luminaire placeholders and columns in native Go. Does not read private .evo projects. File values do not prove DIALux adopted them or performed a calculation.", true, func(in PathInput) (design.BuildingInput, error) {
		p, err := resolve(in.Path)
		if err != nil {
			return design.BuildingInput{}, err
		}
		if err = extension(p, ".stf"); err != nil {
			return design.BuildingInput{}, err
		}
		return design.ReadSTF(p)
	})
	native(s, "dialux_inspect_photometry", "Inspect IES LM-63-2002 or EULUMDAT (.ldt) data, SHA-256, intensity tables and declared lamp parameters. Never infer Ra or CCT from a name or interpret absolute-photometry -1 as output lumens.", true, func(in lighting.PhotometryInput) (lighting.PhotometryResult, error) {
		p, err := resolve(in.Path)
		if err != nil {
			return lighting.PhotometryResult{}, err
		}
		in.Path = p
		if in.TiltPath != "" {
			in.TiltPath, err = resolve(in.TiltPath)
			if err != nil {
				return lighting.PhotometryResult{}, err
			}
		}
		return lighting.InspectPhotometry(in)
	})
	native(s, "dialux_estimate_luminaires", "Estimate an initial luminaire count with the lumen method. Target illuminance, output flux, utilization and maintenance factors require explicit sources. Not a DIALux calculation or proof of uniformity or UGR.", true, lighting.Estimate)
	native(s, "dialux_check_results", "Compare sourced DIALux results with explicit cited criteria. An optional INRS French office profile identifies the activity and requires the cited thresholds in criteria. Confirm the activity and comparison surface. Missing thresholds or measurements and mismatched surfaces cannot pass. "+lighting.FrenchOfficeProfileOptions(), true, lighting.CheckResults)
	no := false
	mcp.AddTool(s, &mcp.Tool{Name: "dialux_status", Description: "Read the Windows DIALux installation, executable version and process window titles.", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &no}}, func(ctx context.Context, _ *mcp.CallToolRequest, _ Empty) (*mcp.CallToolResult, desktop.Status, error) {
		out, err := app.Status(ctx)
		return nil, out, err
	})
	mcp.AddTool(s, &mcp.Tool{Name: "dialux_prepare_native", Description: "Build a new EVO in an isolated Windows DIALux process. Import STF geometry and tagged workplane margins, set site coordinates and time zone, and optionally assign vertical-down IES or LDT photometry by layout position. Supply a matching lamp_data_ldt for manufacturer CRI and CCT missing from IES. With calculate enabled, return native workplane results and directional UGR for supplied observers. Leaves open GUI projects unchanged. Hypothetical data remains hypothetical.", Annotations: &mcp.ToolAnnotations{DestructiveHint: &no, OpenWorldHint: &no}}, func(ctx context.Context, _ *mcp.CallToolRequest, in desktop.NativeInput) (*mcp.CallToolResult, map[string]any, error) {
		out, err := app.PrepareNative(ctx, cfg.Root, in)
		return nil, out, err
	})
	mcp.AddTool(s, &mcp.Tool{Name: "dialux_read_native", Description: "Load an existing .evo through the installed DIALux model, geometry and registered desktop archive readers in an isolated Windows process. Read back the site, rooms, workplane heights, margins and areas, UGR observer definitions, luminaire positions, flux, CRI and CCT. Does not call the running desktop instance or alter the source file. Reader success alone does not prove GUI rendering.", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &no}}, func(ctx context.Context, _ *mcp.CallToolRequest, in PathInput) (*mcp.CallToolResult, map[string]any, error) {
		out, err := app.ReadNative(ctx, cfg.Root, in.Path)
		return nil, out, err
	})
	cached := &mcp.ToolAnnotations{DestructiveHint: &no, IdempotentHint: true, OpenWorldHint: &no}
	for _, def := range []struct {
		name, desc string
		read       func(context.Context, string, string) (map[string]any, error)
	}{
		{"dialux_read_plan", "Read DWG/DXF rooms, dimensions, drawing text, openings and missing parameters using Go. DWG requires ODA File Converter and may cache converted DXF.", cad.ReadPlan},
		{"dialux_read_export", "Read actual DIALux 2D or 3D DWG/DXF exports in Go, including available room geometry, luminaires and result tables. Missing heights and metrics remain unknown. DWG requires ODA.", cad.ReadExport},
	} {
		mcp.AddTool(s, &mcp.Tool{Name: def.name, Description: def.desc, Annotations: cached}, func(ctx context.Context, _ *mcp.CallToolRequest, in PathInput) (*mcp.CallToolResult, map[string]any, error) {
			p, err := resolve(in.Path)
			if err != nil {
				return nil, nil, err
			}
			if err = extension(p, ".dwg", ".dxf"); err != nil {
				return nil, nil, err
			}
			out, err := def.read(ctx, cfg.Root, p)
			return nil, out, err
		})
	}
	mcp.AddTool(s, &mcp.Tool{Name: "dialux_compare_projects", Description: "Compare two STF or DIALux DWG/DXF exports in Go. Return room and luminaire differences and explicitly uncomparable fields. DWG requires ODA.", Annotations: cached}, func(ctx context.Context, _ *mcp.CallToolRequest, in CompareInput) (*mcp.CallToolResult, map[string]any, error) {
		var err error
		in.PathA, err = resolve(in.PathA)
		if err != nil {
			return nil, nil, err
		}
		in.PathB, err = resolve(in.PathB)
		if err != nil {
			return nil, nil, err
		}
		for _, p := range []string{in.PathA, in.PathB} {
			if err = extension(p, ".stf", ".dwg", ".dxf"); err != nil {
				return nil, nil, err
			}
		}
		out, err := cad.CompareProjects(ctx, cfg.Root, in.PathA, in.PathB)
		return nil, out, err
	})
	resolvePDF := func(p string) (string, error) {
		if p == "" {
			return "", nil
		}
		v, err := resolve(p)
		if err == nil {
			err = extension(v, ".pdf")
		}
		return v, err
	}
	mcp.AddTool(s, &mcp.Tool{Name: "dialux_get_standard", Description: "Read one cited table row from the user's UNE-EN 12464-1:2022 PDF in Go with page provenance and per-table column detection. Never supply limits from memory. Requires the user's actual PDF.", Annotations: cached}, func(ctx context.Context, _ *mcp.CallToolRequest, in ReferenceInput) (*mcp.CallToolResult, map[string]any, error) {
		if strings.TrimSpace(in.Reference) == "" {
			return nil, nil, errors.New("reference must not be empty")
		}
		var err error
		in.PDFPath, err = resolvePDF(in.PDFPath)
		if err != nil {
			return nil, nil, err
		}
		out, err := pdfdoc.Requirements(ctx, cfg.Root, in.Reference, in.PDFPath)
		return nil, out, err
	})
	mcp.AddTool(s, &mcp.Tool{Name: "dialux_search_standard", Description: "Search and paginate original rows in the user's standard PDF using Go. The user confirms the applicable row. No substitution of other national standards.", Annotations: cached}, func(ctx context.Context, _ *mcp.CallToolRequest, in SearchInput) (*mcp.CallToolResult, map[string]any, error) {
		if strings.TrimSpace(in.Query) == "" {
			return nil, nil, errors.New("query must not be empty")
		}
		if in.Limit == 0 {
			in.Limit = 20
		}
		if in.Offset < 0 || in.Limit < 1 || in.Limit > 100 {
			return nil, nil, errors.New("offset must be nonnegative and limit must be between 1 and 100")
		}
		var err error
		in.PDFPath, err = resolvePDF(in.PDFPath)
		if err != nil {
			return nil, nil, err
		}
		out, err := pdfdoc.Search(ctx, cfg.Root, in.Query, in.PDFPath, in.Offset, in.Limit)
		return nil, out, err
	})
	mcp.AddTool(s, &mcp.Tool{Name: "dialux_check_export", Description: "Compare reported DIALux DWG/DXF illuminance and uniformity with confirmed rows in the user's UNE-EN PDF using Go. Flag missing measurements or incompatible marginal bands. Workplane height and unexported metrics remain explicitly unchecked; checked-metric results are not full compliance certification. DWG requires ODA.", Annotations: cached}, func(ctx context.Context, _ *mcp.CallToolRequest, in ExportCheckInput) (*mcp.CallToolResult, map[string]any, error) {
		var err error
		in.Path, err = resolve(in.Path)
		if err != nil {
			return nil, nil, err
		}
		if err = extension(in.Path, ".dwg", ".dxf"); err != nil {
			return nil, nil, err
		}
		if in.Criterion == "" {
			in.Criterion = "required"
		}
		if in.Criterion != "required" && in.Criterion != "modified" && in.Criterion != "both" {
			return nil, nil, errors.New("criterion must be required, modified, or both")
		}
		if v := in.MarginalBandM; v != nil && (math.IsNaN(*v) || math.IsInf(*v, 0) || *v < 0) {
			return nil, nil, errors.New("marginal_band_m must be finite and nonnegative")
		}
		in.PDFPath, err = resolvePDF(in.PDFPath)
		if err != nil {
			return nil, nil, err
		}
		out, err := checkExport(ctx, cfg.Root, in)
		return nil, out, err
	})
	s.AddPrompt(&mcp.Prompt{Name: "lighting_design", Description: "Lighting design workflow from requirements and layout to STF import and DIALux result verification"}, func(context.Context, *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		return &mcp.GetPromptResult{Messages: []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: instructions + "\nComplete my lighting design: inspect source drawings/PDFs, confirm missing inputs and sourced standards, inspect photometry and prepare explicit geometry. Use dialux_prepare_native for its supported original-engine workflow. For real evo control start dialux_session_start, retain its PID, then discover and invoke original modules with dialux_session_call. Use native transactions for edits and verify actual asynchronous completion. Export original views with screenshot and original reports with export_report. Check saved data using dialux_read_native and compare actual results against confirmed criteria. Native importer defaults, unmeasured CRI and hypothetical photometry are not product evidence or compliance. For projects in China, use supplied Chinese standard editions, clauses and limits; never substitute UNE limits."}}}}, nil
	})
	return s
}
