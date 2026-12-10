// Package autonomy validates declared engineering evidence before an agent advances a lighting workflow.
package autonomy

// Brief accepts partial evidence so validation can report all missing items in one call.
type Brief struct {
	SchemaVersion int            `json:"schema_version" jsonschema:"Brief schema version; use 1"`
	TargetStage   string         `json:"target_stage" jsonschema:"One of inventory, design, calculate, optimize or release"`
	ProjectID     string         `json:"project_id,omitempty" jsonschema:"Stable project identifier"`
	ScopeRevision string         `json:"scope_revision,omitempty" jsonschema:"Current design and evidence revision; change it after material changes"`
	Artifacts     []Artifact     `json:"artifacts,omitempty" jsonschema:"Source and result evidence referenced by ID throughout the brief"`
	Geometry      *Geometry      `json:"geometry,omitempty"`
	Applicability *Applicability `json:"applicability,omitempty"`
	Rooms         []Room         `json:"rooms,omitempty"`
	Luminaires    []Luminaire    `json:"luminaires,omitempty"`
	Calculation   *Calculation   `json:"calculation,omitempty"`
	Optimization  *Optimization  `json:"optimization,omitempty"`
	Approvals     []Approval     `json:"approvals,omitempty"`
	Review        *Review        `json:"review,omitempty"`
}

type Artifact struct {
	ID      string `json:"id"`
	Role    string `json:"role" jsonschema:"Purpose of the evidence, such as geometry, site_survey, requirement, photometry, backup or result"`
	Locator string `json:"locator" jsonschema:"Local path, publication URL or auditable record identifier"`
	SHA256  string `json:"sha256,omitempty" jsonschema:"Digest of the actual source or evidence artifact when required by a gate"`
}

type Geometry struct {
	ModelEvidenceID     string          `json:"model_evidence_id,omitempty"`
	SourceLengthUnit    string          `json:"source_length_unit,omitempty" jsonschema:"Explicit m, cm, mm, ft or in"`
	MetersPerSourceUnit *float64        `json:"meters_per_source_unit,omitempty"`
	KnownDimension      *KnownDimension `json:"known_dimension,omitempty"`
	CoordinateBasis     string          `json:"coordinate_basis,omitempty" jsonschema:"Document origin, axes and orientation used by the model"`
	AlignmentEvidenceID string          `json:"alignment_evidence_id,omitempty"`
	TopologyEvidenceID  string          `json:"topology_evidence_id,omitempty"`
	AlignmentConfirmed  *bool           `json:"alignment_confirmed,omitempty"`
	TopologyConfirmed   *bool           `json:"topology_confirmed,omitempty"`
}

type KnownDimension struct {
	CheckLocation       string   `json:"check_location,omitempty"`
	ReferenceEvidenceID string   `json:"reference_evidence_id,omitempty" jsonschema:"Independent evidence for the actual length"`
	ExpectedM           *float64 `json:"expected_m,omitempty"`
	ObservedSourceUnits *float64 `json:"observed_source_units,omitempty"`
	ToleranceM          *float64 `json:"tolerance_m,omitempty" jsonschema:"Explicit accepted measurement difference in metres; no default"`
}

type Applicability struct {
	Jurisdiction    string `json:"jurisdiction,omitempty"`
	Basis           string `json:"basis,omitempty" jsonschema:"Project, authority, tender or contract basis that makes these requirements applicable"`
	StandardEdition string `json:"standard_edition,omitempty"`
	EvidenceID      string `json:"evidence_id,omitempty"`
	Confirmed       *bool  `json:"confirmed,omitempty"`
}

type Room struct {
	ID                  string       `json:"id"`
	FloorID             string       `json:"floor_id,omitempty"`
	Use                 string       `json:"use,omitempty"`
	BoundaryEvidenceID  string       `json:"boundary_evidence_id,omitempty" jsonschema:"Source drawing, model or reviewed boundary evidence for this room"`
	HeightM             *float64     `json:"height_m,omitempty"`
	MaintenanceFactor   *float64     `json:"maintenance_factor,omitempty"`
	Reflectance         *Reflectance `json:"reflectance,omitempty"`
	PhysicalEvidenceID  string       `json:"physical_evidence_id,omitempty"`
	Surfaces            []Surface    `json:"surfaces,omitempty"`
	Criteria            []Criterion  `json:"criteria,omitempty"`
	LuminaireIDs        []string     `json:"luminaire_ids,omitempty"`
	PlacementEvidenceID string       `json:"placement_evidence_id,omitempty" jsonschema:"Per-room positions, mounting heights, orientation and layout revision"`
}

type Reflectance struct {
	Ceiling *float64 `json:"ceiling,omitempty"`
	Walls   *float64 `json:"walls,omitempty"`
	Floor   *float64 `json:"floor,omitempty"`
}

type Surface struct {
	ID               string   `json:"id"`
	Kind             string   `json:"kind,omitempty" jsonschema:"horizontal, vertical, cylindrical, wall, ceiling, floor, observer or other"`
	HeightM          *float64 `json:"height_m,omitempty" jsonschema:"Height above finished floor; use zero for a floor surface"`
	MarginalBandM    *float64 `json:"marginal_band_m,omitempty" jsonschema:"Explicit excluded margin for a horizontal, floor or ceiling evaluation surface"`
	ExtentEvidenceID string   `json:"extent_evidence_id,omitempty" jsonschema:"Source for the applicable task area, plane or observer/viewing geometry"`
}

type Criterion struct {
	SurfaceID  string   `json:"surface_id,omitempty"`
	Metric     string   `json:"metric,omitempty" jsonschema:"average_lx, minimum_lx, uniformity_u0, ugr, ra, daylight_autonomy or explicit custom metric"`
	Unit       string   `json:"unit,omitempty" jsonschema:"lx, ratio, index, or a sourced unit for a custom metric"`
	Direction  string   `json:"direction,omitempty" jsonschema:"minimum or maximum"`
	Limit      *float64 `json:"limit,omitempty"`
	Citation   string   `json:"citation,omitempty" jsonschema:"Standard edition and table/row/clause or project requirement reference"`
	EvidenceID string   `json:"evidence_id,omitempty"`
}

type Luminaire struct {
	ID                   string `json:"id"`
	Manufacturer         string `json:"manufacturer,omitempty"`
	Article              string `json:"article,omitempty"`
	Variant              string `json:"variant,omitempty" jsonschema:"Exact optic, output and options where these affect photometry"`
	PhotometryFormat     string `json:"photometry_format,omitempty" jsonschema:"ies, ldt, uld or native_project"`
	PhotometryEvidenceID string `json:"photometry_evidence_id,omitempty"`
	AssignmentEvidenceID string `json:"assignment_evidence_id,omitempty" jsonschema:"Evidence of the exact approved product and its scene/model assignment"`
}

type Calculation struct {
	Mode                     string   `json:"mode,omitempty" jsonschema:"full_project or room_independent; independent rooms do not exchange light"`
	SceneIDs                 []string `json:"scene_ids,omitempty"`
	RoomIDs                  []string `json:"room_ids,omitempty" jsonschema:"Explicit room scope; whole-floor claims require every room to be included"`
	InterreflectionRequired  *bool    `json:"interreflection_required,omitempty" jsonschema:"Whether cross-room light exchange is material to the requested result"`
	ScopeEvidenceID          string   `json:"scope_evidence_id,omitempty"`
	InputProjectEvidenceID   string   `json:"input_project_evidence_id,omitempty" jsonschema:"Exact saved EVO or prepared input artifact for the scratch calculation"`
	InputProjectSHA256       string   `json:"input_project_sha256,omitempty" jsonschema:"Digest of the project revision to calculate"`
	BackupEvidenceID         string   `json:"backup_evidence_id,omitempty"`
	ExpectedVendorBuild      string   `json:"expected_vendor_build,omitempty"`
	ObservedVendorBuild      string   `json:"observed_vendor_build,omitempty"`
	ExpectedToolSchemaSHA256 string   `json:"expected_tool_schema_sha256,omitempty"`
	ObservedToolSchemaSHA256 string   `json:"observed_tool_schema_sha256,omitempty"`
}

type Optimization struct {
	Objective        string   `json:"objective,omitempty"`
	AdjustableInputs []string `json:"adjustable_inputs,omitempty"`
	FixedConstraints []string `json:"fixed_constraints,omitempty"`
	StopCondition    string   `json:"stop_condition,omitempty"`
	MaxCandidates    int      `json:"max_candidates,omitempty" jsonschema:"Explicit 1 to 25 candidate evaluations per run"`
	MaxMinutes       int      `json:"max_minutes,omitempty" jsonschema:"Explicit 1 to 120 minute wall-clock budget per run"`
	CheckpointID     string   `json:"checkpoint_id,omitempty" jsonschema:"Evidence artifact identifying the baseline checkpoint to restore"`
}

type Approval struct {
	Action           string `json:"action" jsonschema:"run_calculation, run_optimization or release_report"`
	ScopeRevision    string `json:"scope_revision"`
	ApprovedBy       string `json:"approved_by" jsonschema:"Human reviewer named in the approval record"`
	ApprovedAt       string `json:"approved_at" jsonschema:"RFC3339 timestamp"`
	RecordEvidenceID string `json:"record_evidence_id"`
	ResultSHA256     string `json:"result_sha256,omitempty" jsonschema:"Digest of the exact result covered by a release approval"`
}

type Review struct {
	Engine                     string   `json:"engine,omitempty" jsonschema:"Must identify DIALux evo for calculation result review"`
	ResultEvidenceID           string   `json:"result_evidence_id,omitempty"`
	QARecordEvidenceID         string   `json:"qa_record_evidence_id,omitempty"`
	ResultProjectSHA256        string   `json:"result_project_sha256,omitempty" jsonschema:"Digest of the input project revision used by these results"`
	Mode                       string   `json:"mode,omitempty"`
	SceneIDs                   []string `json:"scene_ids,omitempty"`
	RoomIDs                    []string `json:"room_ids,omitempty"`
	Completed                  *bool    `json:"completed,omitempty"`
	AllRequiredSurfacesChecked *bool    `json:"all_required_surfaces_checked,omitempty"`
	OpenBlockingIssues         *int     `json:"open_blocking_issues,omitempty"`
}

type Issue struct {
	Code    string `json:"code"`
	Path    string `json:"path" jsonschema:"JSON Pointer to the item needing attention"`
	Message string `json:"message"`
}

type Gate struct {
	Stage             string  `json:"stage"`
	RequiredForTarget bool    `json:"required_for_target"`
	Status            string  `json:"status" jsonschema:"ready, blocked, waiting_for_prior_stage, or not_requested"`
	Issues            []Issue `json:"issues"`
}

type Result struct {
	SchemaVersion    int    `json:"schema_version"`
	TargetStage      string `json:"target_stage"`
	Status           string `json:"status" jsonschema:"ready or blocked for the requested evidence gate"`
	NextStage        string `json:"next_stage,omitempty" jsonschema:"First required stage with an unresolved blocker"`
	Gates            []Gate `json:"gates"`
	EvidenceBoundary string `json:"evidence_boundary"`
}
