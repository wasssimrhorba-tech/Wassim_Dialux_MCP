# Requires caller-supplied project/layout and licensed photometry, plus the installed DIALux evo 14 assemblies.
param(
    [Parameter(Mandatory=$true)][string]$Stf,
    [Parameter(Mandatory=$true)][string]$Layout,
    [Parameter(Mandatory=$true)][string]$DownlightIes,
    [Parameter(Mandatory=$true)][string]$SpotlightIes,
    [Parameter(Mandatory=$true)][double]$Longitude,
    [Parameter(Mandatory=$true)][double]$Latitude,
    [Parameter(Mandatory=$true)][string]$Location,
    [Parameter(Mandatory=$true)][string]$TimeZoneId,
    [string]$Install = 'C:\Program Files\DIAL GmbH\DIALux'
)
$ErrorActionPreference = 'Stop'
$previousOutputEncoding = $OutputEncoding
$OutputEncoding = [System.Text.UTF8Encoding]::new($false)
$root = Split-Path $PSScriptRoot -Parent
$helper = Join-Path $root 'bin\dialux-native\DialuxNativeHost.dll'
if (-not (Test-Path -LiteralPath $helper -PathType Leaf)) { throw 'Build the native helper with scripts/build.ps1 first.' }
$dotnet = (Get-Command dotnet -CommandType Application -ErrorAction Stop | Select-Object -First 1).Source
$work = Join-Path ([IO.Path]::GetTempPath()) ('dialux-native-check-' + [guid]::NewGuid().ToString('N'))
[void][IO.Directory]::CreateDirectory($work)
try {
    $output = Join-Path $work 'verified.evo'
    $request = @{
        longitude_degrees=$Longitude; latitude_degrees=$Latitude; location=$Location; time_zone_id=$TimeZoneId;
        layout_path=(Resolve-Path -LiteralPath $Layout).Path;
        downlight_ies_path=(Resolve-Path -LiteralPath $DownlightIes).Path;
        spotlight_ies_path=(Resolve-Path -LiteralPath $SpotlightIes).Path; calculate=$true
    } | ConvertTo-Json -Compress
    $result = $request | & $dotnet $helper prepare $Install (Join-Path $work 'prepare') (Resolve-Path -LiteralPath $Stf).Path $output
    if ($LASTEXITCODE -ne 0) { throw 'Native preparation or calculation failed.' }
    $calculated = $result | ConvertFrom-Json
    if ($calculated.calculation.state -ne 'Succeeded' -or $calculated.calculation.direct_only -ne $false -or
        $calculated.calculation.calculation_executed -ne $true -or $calculated.calculation.default_mode -ne $true -or
        $calculated.calculation.native_light_textures -ne $true) { throw 'Full native calculation with original light textures did not succeed.' }
    $workplanes = @($calculated.calculation.workplanes)
    if ($workplanes.Count -eq 0) { throw 'Native calculation returned no workplane results.' }
    $readback = & $dotnet $helper inspect $Install (Join-Path $work 'reopen') $output
    if ($LASTEXITCODE -ne 0) { throw 'Original native loader could not reopen the saved project.' }
    $loaded = $readback | ConvertFrom-Json
    if ([Math]::Abs($loaded.site.longitudeDegrees-$Longitude) -gt 1e-9 -or [Math]::Abs($loaded.site.latitudeDegrees-$Latitude) -gt 1e-9 -or $loaded.site.timeZoneId -ne $TimeZoneId) { throw 'Site did not survive native save/reload.' }
    $plans = (Get-Content -LiteralPath $Layout -Raw | ConvertFrom-Json).luminaires
    if (@($plans).Count -eq 0) { throw 'Smoke layout must contain fixtures.' }
    if ($loaded.luminaires.Count -ne $plans.Count) { throw 'Native save/reload lost a fixture.' }
    foreach ($plan in $plans) {
        $fixture = @($loaded.luminaires | Where-Object { $_.name -eq $plan.id })
        if ($fixture.Count -ne 1 -or $fixture[0].nativeLuminaireFluxLm -le 0) { throw 'Native fixture or photometry missing.' }
        for ($axis=0; $axis -lt 3; $axis++) {
            if ([Math]::Abs($fixture[0].position_m[$axis]-$plan.position_m[$axis]) -gt 1e-6) { throw 'Native fixture moved during save/reload.' }
        }
    }
    foreach ($plane in $workplanes) {
        if ($null -eq $plane -or $plane.PointCountX -le 0 -or $plane.PointCountY -le 0 -or $plane.NumValidPoints -le 0) {
            throw 'Native workplane result contains no valid calculation points.'
        }
        $stats = $plane.native_statistics
        foreach ($name in @('minimum_lx', 'average_lx', 'maximum_lx', 'uniformity_u0')) {
            if ($null -eq $stats.$name -or [double]::IsNaN([double]$stats.$name) -or [double]::IsInfinity([double]$stats.$name)) {
                throw "Native workplane statistic '$name' is missing or nonfinite."
            }
        }
        if ($stats.minimum_lx -lt 0 -or $stats.average_lx -le 0 -or $stats.minimum_lx -gt $stats.average_lx -or
            $stats.average_lx -gt $stats.maximum_lx -or $stats.uniformity_u0 -lt 0 -or $stats.uniformity_u0 -gt 1) {
            throw 'Native workplane illuminance statistics are inconsistent.'
        }
    }
    $image = Join-Path $work 'native-illuminance.png'
    $renderRequest = @{
        width=640; height=480; view_type='Renderer'; view_mode='Solid';
        context_id=$workplanes[0].room_id; light_scene_id=$calculated.calculation.light_scene_id;
        false_colors=$true; false_color_type='Illuminance'; light_textures=$true
    } | ConvertTo-Json -Compress
    $renderText = $renderRequest | & $dotnet $helper render $Install (Join-Path $work 'render') $output $image
    if ($LASTEXITCODE -ne 0) { throw 'Original native calculated renderer failed.' }
    $rendered = $renderText | ConvertFrom-Json
    if ($rendered.operation -ne 'render' -or $rendered.renderer_method -notlike '*IView.MakeScreenshot*' -or
        $rendered.render_system -ne 'OpenGL' -or $rendered.calculated_light_textures -ne $true -or
        $rendered.texture_generation.state -ne 'Succeeded' -or $rendered.false_colors -ne $true -or
        $rendered.quantity -ne 'illuminance' -or $rendered.unit -ne 'lx' -or
        $rendered.calculation_executed -ne $false -or $rendered.source_project_modified -ne $false) {
        throw 'Render did not use original saved results, native light textures and the original illuminance screenshot API.'
    }
    if (-not (Test-Path -LiteralPath $image -PathType Leaf) -or (Get-Item -LiteralPath $image).Length -le 8 -or
        $rendered.width -ne 640 -or $rendered.height -ne 480 -or $rendered.bytes -ne (Get-Item -LiteralPath $image).Length) {
        throw 'Original native renderer did not write the expected PNG.'
    }
    Write-Output 'PASS: full native calculation, nonempty workplane statistics, saved site/fixtures and original calculated illuminance PNG.'
} finally {
    $OutputEncoding = $previousOutputEncoding
    Remove-Item -LiteralPath $work -Recurse -Force
}
