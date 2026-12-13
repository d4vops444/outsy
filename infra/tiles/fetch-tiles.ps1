<#
.SYNOPSIS
  Builds the local map tiles for the Braga area, entirely inside Docker.

.DESCRIPTION
  Writes data/tiles/basemap.pmtiles (T1: vector basemap, z0-15) and
  data/tiles/terrain.pmtiles (E1: terrain, z0-15, main file z0-12 merged with one
  regional file z13-15), plus data/tiles/SHA256SUMS. The source addresses and the tool
  image come from infra/tiles/sources.local (git-ignored). Their values, and the host
  names and image names derived from them, are masked in EVERY output line and error
  message (a value is shown as its key name).

  Safety checks:
   - sources.local is validated (anchored patterns) before any docker call.
   - Every extract is first run with --dry-run; it is refused above -MaxDownloadMB.
   - Every container: no extra privileges, read-only root filesystem, memory and process
     limits, a global timeout. show and merge run with no network.
   - Each new file is checked (tile type, zooms, bounds, plausible size) BEFORE it is moved
     into data/tiles; a file that fails is never put in place.

  Idempotent: an output that already exists is NOT rebuilt. Its SHA-256 is compared with
  data/tiles/SHA256SUMS; if it does not match (or is not listed) the script stops with an
  error and does not overwrite anything. The "already exists" path checks only that
  checksum, not the bbox or the zoom range: if you change the bbox or the zoom limits,
  run with -Force, which rebuilds both files. Intermediate pieces live in
  data/tiles/tmp and are always deleted.

  Run from the repo root, in PowerShell:
    powershell -ExecutionPolicy Bypass -File infra/tiles/fetch-tiles.ps1

.PARAMETER Force
  Rebuild both files even if they exist.
.PARAMETER SourcesFile
  KEY=value file with T1_URL, E1_URL, E1_BASE_URL, E1_MANIFEST_URL, E1_REGIONAL_NAME, PMTILES_IMAGE (default: infra/tiles/sources.local).
.PARAMETER MaxDownloadMB
  Refuse an extract whose dry-run says it would transfer more than this (default 2048).
.PARAMETER TimeoutMinutes
  Kill any single container that runs longer than this (default 30).
.PARAMETER OutDir
  Output folder (default data/tiles). Only for tests.
#>
[CmdletBinding()]
param(
    [switch]$Force,
    [string]$SourcesFile = '',
    [int]$MaxDownloadMB = 2048,
    [int]$TimeoutMinutes = 30,
    [string]$OutDir = ''
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

# --- What to extract (the only things that change between areas) ---------------
$BBox          = @(-8.79, 41.28, -8.07, 41.80)   # minLon,minLat,maxLon,maxLat: about 30 km around the Se de Braga, Portugal only
$BasemapMaxZ   = 15
$TerrainMainZ  = 12                              # the main terrain file only goes to z12
$RegionalMaxZ  = 15
# Plausible size of each result for THIS bbox and zoom range (bytes); change them with the bbox.
$BasemapSize   = @(10MB, 300MB)
$TerrainSize   = @(100MB, 1500MB)
$BoundsTol     = 0.02                            # degrees

if (-not $SourcesFile) { $SourcesFile = Join-Path $PSScriptRoot 'sources.local' }
$Root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$Out  = if ($OutDir) { $OutDir } else { Join-Path $Root 'data\tiles' }
$Tmp  = Join-Path $Out 'tmp'
$SumsFile = Join-Path $Out 'SHA256SUMS'
$BBoxArg = ($BBox | ForEach-Object { $_.ToString([Globalization.CultureInfo]::InvariantCulture) }) -join ','

# --- Masking: never let a source value (or a name derived from it) reach the screen ---
$script:Masks = @()
function Add-Mask([string]$Text, [string]$Label, [int]$MinLen = 3) {
    if ([string]::IsNullOrWhiteSpace($Text) -or $Text.Length -lt $MinLen) { return }
    $script:Masks += [pscustomobject]@{ Re = [regex]::new([regex]::Escape($Text), 'IgnoreCase'); Label = $Label; Len = $Text.Length }
}
function Mask([string]$Text) {
    if ($null -eq $Text) { return '' }
    foreach ($m in ($script:Masks | Sort-Object Len -Descending)) { $Text = $m.Re.Replace($Text, $m.Label) }
    return [regex]::Replace($Text, 'https?://[^/\s"'']+', '<host>')
}
function Say([string]$Text) { Write-Host (Mask $Text) }

function Read-Sources([string]$Path) {
    if (-not (Test-Path -LiteralPath $Path)) {
        throw 'the sources file was not found. Copy infra/tiles/sources.local.example to infra/tiles/sources.local and fill it in (see infra/tiles/README.md).'
    }
    $map = @{}
    foreach ($line in Get-Content -LiteralPath $Path -Encoding UTF8) {
        if ($line -match '^\s*(T1_URL|E1_URL|E1_BASE_URL|E1_MANIFEST_URL|E1_REGIONAL_NAME|PMTILES_IMAGE)=(.*)$') { $map[$Matches[1]] = $Matches[2].Trim().TrimStart([char]0xFEFF) }
    }
    return $map
}

# --- Docker: one throwaway container per call, output masked, global timeout ----------
$ContainerUser = '65534:65534'   # nobody; if a bind mount ever refuses writes, see README
function Invoke-Tool {
    param([string[]]$ToolArgs, [string]$RwDir = '', [string]$RoDir = '', [switch]$Network, [switch]$Quiet)
    $name = 'tiles-' + [guid]::NewGuid().ToString('N').Substring(0, 12)
    $a = @('run', '--rm', '--init', '--name', $name, '--read-only', '--tmpfs', '/tmp', '--cap-drop', 'ALL',
        '--security-opt', 'no-new-privileges', '--memory', '2g', '--pids-limit', '256', '--user', $ContainerUser)
    if (-not $Network) { $a += @('--network', 'none') }
    if ($RwDir) { $a += @('-v', "${RwDir}:/work") }
    if ($RoDir) { $a += @('-v', "${RoDir}:/ro:ro") }
    $a += $Src.PMTILES_IMAGE
    $a += $ToolArgs
    $psi = New-Object System.Diagnostics.ProcessStartInfo
    $psi.FileName = 'docker'
    # values were validated to hold no quotes or whitespace; only local paths may have spaces
    $psi.Arguments = ($a | ForEach-Object { if ($_ -match '\s') { '"' + $_ + '"' } else { $_ } }) -join ' '
    $psi.UseShellExecute = $false; $psi.RedirectStandardOutput = $true; $psi.RedirectStandardError = $true; $psi.CreateNoWindow = $true
    $p = [System.Diagnostics.Process]::Start($psi)
    try {
        $so = $p.StandardOutput.ReadToEndAsync(); $se = $p.StandardError.ReadToEndAsync()
        if (-not $p.WaitForExit($TimeoutMinutes * 60 * 1000)) {
            & docker kill $name *> $null
            try { $p.Kill() } catch { }
            throw "a tool container ran longer than $TimeoutMinutes minutes and was killed."
        }
        $p.WaitForExit()
        $lines = @(($so.Result + "`n" + $se.Result) -split "\r?\n|\r" | Where-Object { $_.Trim() })
        $lines = @($lines | ForEach-Object { Mask $_ })
        if (-not $Quiet) { $lines | ForEach-Object { Write-Host "    $_" } }
        if ($p.ExitCode -ne 0) {
            if ($Quiet) { $lines | ForEach-Object { Write-Host "    $_" } }
            throw "the tool container exited with code $($p.ExitCode) (masked output above)."
        }
        return , $lines
    } finally { $p.Dispose() }
}

function ConvertTo-Bytes([string]$Num, [string]$Unit) {
    $f = @{ B = 1; kB = 1e3; MB = 1e6; GB = 1e9; TB = 1e12 }[$Unit]
    return [double]::Parse($Num, [Globalization.CultureInfo]::InvariantCulture) * $f
}

# Dry-run first: refuse above the cap. Then the real extract into data/tiles/tmp.
function Invoke-Extract([string]$Label, [string]$Url, [string]$OutFile, [int]$MaxZ) {
    $common = @('extract', $Url, "/work/$OutFile", "--bbox=$BBoxArg", "--maxzoom=$MaxZ")
    $dry = Invoke-Tool -ToolArgs ($common + '--dry-run') -RwDir $Tmp -Network -Quiet
    $hit = $dry | Where-Object { $_ -match 'transferred ([\d.]+) ?(B|kB|MB|GB|TB)\b' } | Select-Object -First 1
    if (-not $hit) { throw "$Label dry-run: could not read the transfer size from the tool output." }
    $null = $hit -match 'transferred ([\d.]+) ?(B|kB|MB|GB|TB)\b'
    $bytes = ConvertTo-Bytes $Matches[1] $Matches[2]
    Say ([string]::Format([Globalization.CultureInfo]::InvariantCulture, "    {0}: dry-run would transfer {1:N1} MB (limit {2} MB)", $Label, ($bytes / 1e6), $MaxDownloadMB))
    if ($bytes -gt $MaxDownloadMB * 1e6) { throw "$Label dry-run exceeds the limit of $MaxDownloadMB MB (raise -MaxDownloadMB on purpose, or check the bbox and the sources)." }
    Invoke-Tool -ToolArgs (@('extract', '-q') + $common[1..($common.Count - 1)]) -RwDir $Tmp -Network -Quiet | Out-Null
}

# Header of a file, as a hashtable; prints only harmless fields.
function Get-Header([string]$Dir, [string]$File, [switch]$Print) {
    $lines = Invoke-Tool -ToolArgs @('show', "/ro/$File") -RoDir $Dir -Quiet
    $h = @{ attribution = $false; timestamp = '' }
    foreach ($l in $lines) {
        if ($l -match '^tile type: (\w+)$') { $h.type = $Matches[1] }
        elseif ($l -match '^min zoom: (\d+)$') { $h.minz = [int]$Matches[1] }
        elseif ($l -match '^max zoom: (\d+)$') { $h.maxz = [int]$Matches[1] }
        elseif ($l -match '^bounds: \(long: (-?[\d.]+), lat: (-?[\d.]+)\) \(long: (-?[\d.]+), lat: (-?[\d.]+)\)$') { $h.bounds = @(1..4 | ForEach-Object { [double]$Matches[$_] }) }
        elseif ($l -match '^addressed tiles count: (\d+)$') { $h.addressed = $Matches[1] }
        elseif ($l -match '^tile entries count: (\d+)$') { $h.entries = $Matches[1] }
        elseif ($l -match '^clustered: (true|false)$') { $h.clustered = $Matches[1] }
        elseif ($l -match '^attribution\s+\S') { $h.attribution = $true }
        elseif ($l -match 'osmosisreplicationtime\s+(\S+)') {
            $ts = $Matches[1]
            if ($ts -notmatch '^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$') { throw 'unexpected value in the header timestamp field.' }
            $h.timestamp = $ts
        }
    }
    if ($Print) {
        foreach ($k in 'type', 'minz', 'maxz', 'addressed', 'entries', 'clustered') { if ($h.ContainsKey($k)) { Say "    ${k}: $($h[$k])" } }
        if ($h.ContainsKey('bounds')) { Say ("    bounds: {0}" -f (($h.bounds | ForEach-Object { $_.ToString('0.000000', [Globalization.CultureInfo]::InvariantCulture) }) -join ', ')) }
        if ($h.timestamp) { Say "    data timestamp (osmosisreplicationtime): $($h.timestamp)" }
        Say "    attribution field: $(if ($h.attribution) { 'present' } else { 'absent' })"
    }
    return $h
}

# Assert what a freshly built file must look like; throws (the file is not moved into place) if not.
function Assert-Built([string]$File, [string]$Type, [long[]]$SizeRange) {
    $h = Get-Header -Dir $Tmp -File $File
    if ($h.type -ne $Type) { throw "$File : unexpected tile type '$($h.type)' (expected $Type)." }
    if ($h.minz -ne 0 -or $h.maxz -ne 15) { throw "$File : unexpected zoom range $($h.minz)-$($h.maxz) (expected 0-15)." }
    if (-not $h.ContainsKey('bounds')) { throw "$File : no bounds in the header." }
    for ($i = 0; $i -lt 4; $i++) { if ([math]::Abs($h.bounds[$i] - $BBox[$i]) -gt $BoundsTol) { throw "$File : bounds differ from the requested bbox." } }
    $len = (Get-Item -LiteralPath (Join-Path $Tmp $File)).Length
    if ($len -lt $SizeRange[0] -or $len -gt $SizeRange[1]) { throw "$File : size $len bytes is outside the plausible range $($SizeRange[0])-$($SizeRange[1])." }
}

function Get-Sha([string]$File) { return (Get-FileHash -Algorithm SHA256 -LiteralPath (Join-Path $Out $File)).Hash.ToLower() }
function Read-Sums {
    $m = @{}
    if (Test-Path -LiteralPath $SumsFile) { foreach ($l in Get-Content -LiteralPath $SumsFile) { if ($l -match '^([0-9a-f]{64}) \*(\S+)$') { $m[$Matches[2]] = $Matches[1] } } }
    return $m
}
function Write-Sums([hashtable]$m) {
    $text = (($m.Keys | Sort-Object | ForEach-Object { "$($m[$_]) *$_" }) -join "`n") + "`n"
    [IO.File]::WriteAllText($SumsFile, $text, (New-Object Text.UTF8Encoding $false))
}
function Report-File([string]$File) {
    $len = (Get-Item -LiteralPath (Join-Path $Out $File)).Length
    Say "    sha256: $(Get-Sha $File)"
    Say ([string]::Format([Globalization.CultureInfo]::InvariantCulture, "    size:   {0} bytes ({1:N1} MiB)", $len, ($len / 1MB)))
}

# One output file: skip (after checking its checksum) or build in tmp, assert, move, record.
function Build-One([string]$File, [string]$Type, [long[]]$SizeRange, [scriptblock]$Build) {
    $dest = Join-Path $Out $File
    $sums = Read-Sums
    if ((Test-Path -LiteralPath $dest) -and -not $Force) {
        if (-not $sums.ContainsKey($File)) { throw "$File exists but has no checksum in SHA256SUMS. Nothing was changed. Use -Force to rebuild it." }
        if ((Get-Sha $File) -ne $sums[$File]) { throw "$File does not match SHA256SUMS (changed or corrupt). Nothing was overwritten. Use -Force to rebuild it." }
        Say '    already exists and matches SHA256SUMS: skipped (use -Force to rebuild)'
    } else {
        New-Item -ItemType Directory -Force -Path $Tmp | Out-Null
        & $Build
        Assert-Built $File $Type $SizeRange
        Move-Item -LiteralPath (Join-Path $Tmp $File) -Destination $dest -Force
        $sums = Read-Sums; $sums[$File] = Get-Sha $File; Write-Sums $sums
        Say '    built, checked and recorded in SHA256SUMS'
    }
    $null = Get-Header -Dir $Out -File $File -Print
    Report-File $File
}

try {
    # --- Load and validate sources.local (before any docker call) -------------------------
    $Src = Read-Sources $SourcesFile
    foreach ($k in 'T1_URL', 'E1_URL', 'E1_BASE_URL', 'E1_MANIFEST_URL', 'E1_REGIONAL_NAME', 'PMTILES_IMAGE') {
        if (-not $Src.ContainsKey($k) -or [string]::IsNullOrWhiteSpace($Src[$k])) { throw "sources file: key $k is missing or empty." }
    }
    # register the masks first, so that even a validation message could never leak a value
    foreach ($k in 'T1_URL', 'E1_URL', 'E1_BASE_URL', 'E1_MANIFEST_URL') {
        Add-Mask $Src[$k] $k
        try {
            $u = [uri]$Src[$k]; Add-Mask $u.Host '<host>'; Add-Mask $u.Authority '<host>'
            foreach ($seg in ($u.AbsolutePath -split '/')) { Add-Mask $seg '<path>' 4 }
        } catch { }
    }
    Add-Mask $Src.E1_REGIONAL_NAME 'E1_REGIONAL_NAME'
    $img = $Src.PMTILES_IMAGE
    Add-Mask $img 'PMTILES_IMAGE'
    $parts = $img -split '@', 2
    Add-Mask $parts[0] 'PMTILES_IMAGE'
    if ($parts.Count -gt 1) { Add-Mask $parts[1] '<digest>'; Add-Mask ($parts[1] -replace '^sha256:', '') '<digest>' }
    $ref = $parts[0]
    if ($ref.LastIndexOf(':') -gt $ref.LastIndexOf('/')) { $ref = $ref.Substring(0, $ref.LastIndexOf(':')) }
    Add-Mask $ref '<image>'
    $segs = $ref -split '/'
    for ($i = 0; $i -lt $segs.Count; $i++) { Add-Mask $segs[$i] $(if ($i -eq 0 -and $segs.Count -gt 1 -and $segs[0] -match '[.:]') { '<host>' } else { '<image>' }) 4 }
    $script:Masks = @($script:Masks | Sort-Object Len -Descending)

    $urlRe = '^https://[A-Za-z0-9.-]+(:\d{1,5})?(/[^\s"''`<>?#\x00-\x1f\x7f]*)?$'
    foreach ($k in 'T1_URL', 'E1_URL', 'E1_BASE_URL', 'E1_MANIFEST_URL') {
        if ($Src[$k] -match 'example\.invalid') { throw "sources file: $k still has the example placeholder." }
        if ($Src[$k] -cnotmatch $urlRe) { throw "sources file: $k must be an https address (host, optional port and path), with no spaces, quotes, control characters, query or fragment." }
    }
    $rn = $Src.E1_REGIONAL_NAME
    if ($rn -ceq 'regional-file-name') { throw 'sources file: E1_REGIONAL_NAME still has the example placeholder.' }
    if ($rn -cnotmatch '^[A-Za-z0-9][A-Za-z0-9._-]*$' -or $rn.Contains('..') -or $rn -match '\.pmtiles$') {
        throw 'sources file: E1_REGIONAL_NAME must be a plain file name: letters, digits, dot, underscore or hyphen, no slash, no "..", no .pmtiles extension.'
    }
    $RegionalFile = $rn
    if ($img -match '<registry>') { throw 'sources file: PMTILES_IMAGE still has the example placeholder.' }
    if ($img -cnotmatch '^[a-z0-9][a-z0-9./_-]*(:[A-Za-z0-9._-]+)?@sha256:[0-9a-f]{64}$') {
        throw 'sources file: PMTILES_IMAGE must look like <registry>/<name>[:<tag>]@sha256:<64 hex digits> (lowercase, no quotes, spaces, = or ;).'
    }
    $Src.E1_BASE_URL = $Src.E1_BASE_URL.TrimEnd('/')
    if (([uri]$Src.E1_MANIFEST_URL).Host -ne ([uri]$Src.E1_BASE_URL).Host) { throw 'sources file: E1_MANIFEST_URL must be on the same host as E1_BASE_URL.' }
    Add-Mask $Src.E1_BASE_URL 'E1_BASE_URL'
    $script:Masks = @($script:Masks | Sort-Object Len -Descending)

    if (-not (Get-Command docker -ErrorAction SilentlyContinue)) { throw 'docker was not found. Install Docker Desktop and start it, then run this script again.' }

    New-Item -ItemType Directory -Force -Path $Out | Out-Null
    if (Test-Path -LiteralPath $Tmp) { Remove-Item -LiteralPath $Tmp -Recurse -Force -ErrorAction SilentlyContinue }  # leftovers of a dead run

    # --- T1: basemap -------------------------------------------------------------------------
    Say "[1/2] basemap.pmtiles (T1, z0-$BasemapMaxZ, bbox $BBoxArg)"
    if ($Src.T1_URL -match '(\d{4})(\d{2})(\d{2})\.pmtiles$') { Say "    T1 build date: $($Matches[1])-$($Matches[2])-$($Matches[3])" }
    Build-One 'basemap.pmtiles' 'mvt' $BasemapSize {
        Invoke-Extract 'T1' $Src.T1_URL 'basemap.pmtiles' $BasemapMaxZ
    }

    # --- E1: terrain = main file (z0-12) + one regional file (z13-15), merged ----------------
    Say "[2/2] terrain.pmtiles (E1, z0-$RegionalMaxZ, bbox $BBoxArg)"
    Build-One 'terrain.pmtiles' 'webp' $TerrainSize {
        # The manifest is only read to print and check; it never decides what is downloaded.
        $r = Invoke-WebRequest -Uri $Src.E1_MANIFEST_URL -UseBasicParsing -MaximumRedirection 0 -TimeoutSec 60
        if ($r.BaseResponse.ResponseUri.Host -ne ([uri]$Src.E1_MANIFEST_URL).Host) { throw 'the manifest came from an unexpected host.' }
        if ($r.RawContentLength -gt 4MB -or $r.Content.Length -gt 4MB) { throw 'the manifest is larger than expected (4 MiB).' }
        $manifest = $r.Content | ConvertFrom-Json
        if ([string]$manifest.version -notmatch '^\d{1,3}\.\d{1,3}\.\d{1,3}$') { throw 'the manifest version has an unexpected format.' }
        $entry = @($manifest.items | Where-Object { $_.name -ceq "$RegionalFile.pmtiles" })
        if ($entry.Count -ne 1) { throw "the regional file named by E1_REGIONAL_NAME is not listed exactly once in the manifest." }
        $e = $entry[0]
        foreach ($f in 'min_zoom', 'max_zoom') { if ([string]$e.$f -notmatch '^\d{1,2}$') { throw "manifest field $f has an unexpected format." } }
        foreach ($f in 'min_lon', 'min_lat', 'max_lon', 'max_lat') { if ($e.$f -isnot [double] -and $e.$f -isnot [int] -and $e.$f -isnot [long] -and $e.$f -isnot [decimal]) { throw "manifest field $f is not a number." } }
        $minz = [int]$e.min_zoom; $maxz = [int]$e.max_zoom
        if ($minz -le $TerrainMainZ) { throw "regional min zoom $minz overlaps the main file (z0-$TerrainMainZ): the merge needs disjoint pieces." }
        if ($maxz -lt $RegionalMaxZ) { throw "regional max zoom $maxz is below the requested z$RegionalMaxZ." }
        if ($e.min_lon -gt $BBox[0] -or $e.min_lat -gt $BBox[1] -or $e.max_lon -lt $BBox[2] -or $e.max_lat -lt $BBox[3]) { throw 'the regional file does not cover the whole bbox.' }
        Say "    E1 manifest version: $($manifest.version); regional z$minz-$maxz covers the bbox"
        Invoke-Extract 'E1 main' $Src.E1_URL 'terrain-main.pmtiles' $TerrainMainZ
        Invoke-Extract 'E1 regional' "$($Src.E1_BASE_URL)/$RegionalFile.pmtiles" 'terrain-regional.pmtiles' $RegionalMaxZ
        # The two pieces are disjoint (z0-12 and z13-15), which is what merge requires. No network needed.
        Invoke-Tool -ToolArgs @('merge', '-q', '/work/terrain-main.pmtiles', '/work/terrain-regional.pmtiles', '/work/terrain.pmtiles') -RwDir $Tmp -Quiet | Out-Null
    }
    Say 'Done.'
}
catch {
    Write-Host ('ERROR: ' + (Mask $_.Exception.Message)) -ForegroundColor Red
    exit 1
}
finally {
    if (Test-Path -LiteralPath $Tmp) { Remove-Item -LiteralPath $Tmp -Recurse -Force -ErrorAction SilentlyContinue }
}
