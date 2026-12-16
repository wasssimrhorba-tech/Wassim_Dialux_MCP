package lighting

// PhotometryInput identifies the actual photometric file, never a product name.
type PhotometryInput struct {
	LDTLampSet int    `json:"ldt_lamp_set,omitempty" jsonschema:"One-based EULUMDAT lamp set to inspect, default 1"`
	Path       string `json:"path" jsonschema:"Path to an IES LM-63-2002 (.ies) or EULUMDAT (.ldt) file"`
	TiltPath   string `json:"tilt_path,omitempty" jsonschema:"Explicit path to the external TLT file named by TILT; required only for external tilt data"`
}

type TiltData struct {
	Geometry  int       `json:"geometry" jsonschema:"LM-63 lamp-to-luminaire geometry: 1, 2, or 3"`
	AnglesDeg []float64 `json:"angles_deg" jsonschema:"Tilt angles in strictly increasing order"`
	Factors   []float64 `json:"factors" jsonschema:"Declared tilt multipliers; not applied without a specified luminaire orientation"`
	Path      string    `json:"path,omitempty" jsonschema:"External tilt source path, when applicable"`
	SHA256    string    `json:"sha256,omitempty" jsonschema:"SHA-256 of the external tilt source bytes"`
}

type PhotometryResult struct {
	TestID              string      `json:"test_id,omitempty" jsonschema:"Declared test certificate identifier"`
	CRI                 *float64    `json:"cri,omitempty" jsonschema:"Declared color rendering index for the selected LDT lamp set when numeric"`
	ColorTemperatureK   *float64    `json:"color_temperature_k,omitempty" jsonschema:"Declared color temperature in kelvins for the selected LDT lamp set when numeric"`
	LDT                 *LDTData    `json:"ldt,omitempty" jsonschema:"EULUMDAT equipment, geometry and measurement details"`
	Path                string      `json:"path" jsonschema:"Absolute path of the inspected file"`
	SHA256              string      `json:"sha256" jsonschema:"SHA-256 of the original file bytes"`
	Format              string      `json:"format" jsonschema:"Validated photometric format and revision"`
	Provenance          string      `json:"provenance" jsonschema:"Primary format specification and relevant sections"`
	Manufacturer        string      `json:"manufacturer" jsonschema:"Declared manufacturer or EULUMDAT manufacturer/database line"`
	Name                string      `json:"name" jsonschema:"Declared luminaire name"`
	CatalogNumber       string      `json:"catalog_number,omitempty" jsonschema:"Declared article number"`
	PhotometryMode      string      `json:"photometry_mode" jsonschema:"Absolute or relative per the source format"`
	LampCount           int         `json:"lamp_count" jsonschema:"Lamp count or absolute LDT emitter count"`
	LumensPerLamp       *float64    `json:"lumens_per_lamp,omitempty" jsonschema:"Declared relative lamp lumens; absent for absolute photometry"`
	DeclaredLampFluxLM  *float64    `json:"declared_lamp_flux_lm,omitempty" jsonschema:"Number of lamps times declared lamp lumens; this is lamp flux, not luminaire output flux"`
	InputPowerW         *float64    `json:"input_power_w,omitempty" jsonschema:"Positive declared total luminaire input watts, including ballast; absent when zero is declared"`
	CandelaMultiplier   float64     `json:"candela_multiplier" jsonschema:"File multiplier applied to the returned candela matrix"`
	BallastFactor       float64     `json:"ballast_factor" jsonschema:"IES ballast factor or 1 for EULUMDAT"`
	PhotometricType     int         `json:"photometric_type" jsonschema:"1 is Type C, 2 is Type B, 3 is Type A"`
	Units               string      `json:"units" jsonschema:"Source units of length: feet, meters or millimeters"`
	LuminousDimensionsM []float64   `json:"luminous_dimensions_m" jsonschema:"Emitting width, length or diameter, and C0 height in meters. LDT width 0 denotes circular. IES signed shape encodings preserved"`
	VerticalAnglesDeg   []float64   `json:"vertical_angles_deg" jsonschema:"Validated vertical measurement angles"`
	HorizontalAnglesDeg []float64   `json:"horizontal_angles_deg" jsonschema:"C-planes represented in candela rows, in file order including LDT symmetry wrapping"`
	Candela             [][]float64 `json:"candela" jsonschema:"Horizontal-major intensity matrix in candela after file multiplier and ballast factor, before tilt adjustment"`
	LampPositionDeg     []float64   `json:"lamp_position_deg,omitempty" jsonschema:"Declared horizontal and vertical LAMPPOSITION angles; supersedes tilt geometry according to LM-63 Annex E"`
	Tilt                *TiltData   `json:"tilt,omitempty" jsonschema:"Validated tilt data when supplied; no orientation is assumed"`
	Warnings            []string    `json:"warnings" jsonschema:"Limits of what this file proves, including absent flux or color information"`
}

type EstimateInput struct {
	AreaM2                  float64  `json:"area_m2" jsonschema:"Positive task area in square meters"`
	TargetAverageLX         float64  `json:"target_average_lx" jsonschema:"Explicit required maintained average illuminance in lux"`
	TargetSource            string   `json:"target_source" jsonschema:"Citation or exercise source for the target illuminance"`
	LuminaireFluxLM         float64  `json:"luminaire_flux_lm" jsonschema:"Positive luminaire output lumens, not bare-lamp lumens"`
	FluxSource              string   `json:"flux_source" jsonschema:"Photometric file or manufacturer evidence for luminaire output flux"`
	UtilizationFactor       float64  `json:"utilization_factor" jsonschema:"Explicit utilization factor greater than zero and at most one"`
	UtilizationFactorSource string   `json:"utilization_factor_source" jsonschema:"Source or calculation supporting the utilization factor for this room"`
	MaintenanceFactor       float64  `json:"maintenance_factor" jsonschema:"Explicit maintenance factor greater than zero and at most one"`
	MaintenanceFactorSource string   `json:"maintenance_factor_source" jsonschema:"Exercise or maintenance-plan source for the maintenance factor"`
	PowerPerLuminaireW      *float64 `json:"power_per_luminaire_w,omitempty" jsonschema:"Optional positive actual luminaire input watts for estimating W per square meter"`
}

type EstimateResult struct {
	Count              int      `json:"count" jsonschema:"Whole luminaire count rounded upward by the lumen method"`
	EstimatedAverageLX float64  `json:"estimated_average_lx" jsonschema:"Estimated maintained average lux at the rounded count"`
	PowerDensityWM2    *float64 `json:"power_density_w_m2,omitempty" jsonschema:"Estimated installed lighting input power per square meter"`
	Formula            string   `json:"formula" jsonschema:"Calculation used for the estimate"`
	Warnings           []string `json:"warnings" jsonschema:"Why this estimate does not establish uniformity, glare, or compliance"`
}

type Criteria struct {
	Source              string   `json:"source" jsonschema:"Exact citation for these supplied criteria, such as standard table and row or exercise statement"`
	MinimumAverageLX    *float64 `json:"minimum_average_lx,omitempty" jsonschema:"Minimum maintained mean illuminance in lux, if a cited criterion exists"`
	MinimumLX           *float64 `json:"minimum_lx,omitempty" jsonschema:"Minimum point illuminance in lux, only if explicitly required by the cited source"`
	MinimumUniformityU0 *float64 `json:"minimum_uniformity_u0,omitempty" jsonschema:"Minimum uniformity Emin divided by Eavg, between zero and one"`
	MaximumUGR          *float64 `json:"maximum_ugr,omitempty" jsonschema:"Maximum permitted calculated UGR, if specified"`
	MinimumRa           *float64 `json:"minimum_ra,omitempty" jsonschema:"Minimum general color rendering index Ra, if specified"`
}

type CheckInput struct {
	MeasurementSource     string   `json:"measurement_source" jsonschema:"DIALux report or calculation source identifying the measured room and surface"`
	AverageLX             *float64 `json:"average_lx,omitempty" jsonschema:"DIALux maintained mean illuminance in lux on the evaluated surface"`
	MinimumLX             *float64 `json:"minimum_lx,omitempty" jsonschema:"DIALux minimum illuminance in lux on that same surface"`
	UniformityU0          *float64 `json:"uniformity_u0,omitempty" jsonschema:"DIALux U0 on that surface; may instead be derived from minimum and mean lux"`
	UGR                   *float64 `json:"ugr,omitempty" jsonschema:"Worst applicable DIALux UGR result for the cited viewing conditions"`
	Ra                    *float64 `json:"ra,omitempty" jsonschema:"Documented actual general color rendering index; never inferred from product names"`
	CriteriaProfile       string   `json:"criteria_profile,omitempty" jsonschema:"Optional French office activity ID from the tool description. It supplies no thresholds. Provide the four cited limits in criteria."`
	Criteria              Criteria `json:"criteria,omitempty" jsonschema:"Explicit cited criteria. With criteria_profile, supply source, minimum_average_lx, minimum_uniformity_u0, maximum_ugr and minimum_ra."`
	ExpectedWorkplaneM    *float64 `json:"expected_workplane_m,omitempty" jsonschema:"Required working-plane height above finished floor"`
	ActualWorkplaneM      *float64 `json:"actual_workplane_m,omitempty" jsonschema:"Working-plane height used in the DIALux calculation"`
	ExpectedMarginalBandM *float64 `json:"expected_marginal_band_m,omitempty" jsonschema:"Required excluded marginal band width"`
	ActualMarginalBandM   *float64 `json:"actual_marginal_band_m,omitempty" jsonschema:"Excluded marginal band width actually used in DIALux"`
}

type CriterionCheck struct {
	Metric    string   `json:"metric" jsonschema:"Evaluated metric"`
	Status    string   `json:"status" jsonschema:"pass, fail, or inconclusive for this supplied criterion"`
	Measured  *float64 `json:"measured,omitempty" jsonschema:"Actual value used in the comparison, when known"`
	Required  *float64 `json:"required,omitempty" jsonschema:"Explicit criterion limit, when supplied"`
	Direction string   `json:"direction" jsonschema:"minimum or maximum as appropriate"`
	Reason    string   `json:"reason,omitempty" jsonschema:"Missing evidence, comparison, or surface mismatch explanation"`
}

type CheckResult struct {
	Status            string           `json:"status" jsonschema:"pass or fail only for all supplied criteria; inconclusive when evidence or surface agreement is missing"`
	CriteriaSource    string           `json:"criteria_source" jsonschema:"User-supplied citation for the criteria"`
	MeasurementSource string           `json:"measurement_source" jsonschema:"User-supplied DIALux evidence source"`
	Checks            []CriterionCheck `json:"checks" jsonschema:"Individual comparisons, including unknown criteria and surface agreement"`
	Warnings          []string         `json:"warnings" jsonschema:"Limits of this comparison; no claim of full standards compliance"`
}
