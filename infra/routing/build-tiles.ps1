# Builds the Valhalla tiles into the Docker volume "valhalla-tiles" (ADR 0009, issue #78).
# Run from anywhere in PowerShell:  .\infra\routing\build-tiles.ps1
# The extract must already be in data\routing\, and its SHA-256 (PBF_SHA256) in infra\routing\sources.local (see README).
# The build container has no network, no capabilities, a read-only root filesystem, a memory cap and a CPU cap.
param(
    [string]$PbfName = 'portugal-261228.osm.pbf',
    [string]$Volume = 'valhalla-tiles',
    [string]$Sources = (Join-Path $PSScriptRoot 'sources.local'),
    [int]$Threads = 4,
    [string]$Memory = '5g'
)

$ErrorActionPreference = 'Stop'
$Root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
$In = Join-Path $Root 'data\routing'
$Config = Join-Path $PSScriptRoot 'valhalla.json'
$Compose = Join-Path $Root 'infra\docker-compose.yml'

# The image is read from the compose file, the only place it is written down (tag for the version, digest to pin it;
# Dependabot updates it there). Compose needs the variable POSTGRES_PASSWORD to exist to read the file; the value is not used.
if (-not $env:POSTGRES_PASSWORD) { $env:POSTGRES_PASSWORD = 'unused' }
$Image = @(docker compose -f $Compose --profile routing config --images valhalla)[0]
if ($Image -notmatch '^ghcr\.io/valhalla/valhalla:[0-9][0-9.]*@sha256:[0-9a-f]{64}$') { throw "Unexpected Valhalla image in the compose file: '$Image'" }

# The build empties the volume it is given, and the first step runs as root. A typo such as -Volume outsy_pgdata
# (the database) or a Windows path would wipe the wrong thing, so only names that look like the tiles volume pass.
if ($Volume -notmatch '^valhalla-tiles[A-Za-z0-9._-]*$') { throw "Refusing -Volume '$Volume': the name must start with 'valhalla-tiles'." }
if (-not (Test-Path (Join-Path $In $PbfName))) { throw "Missing $In\$PbfName" }

# The expected SHA-256 of the extract is pinned by a person, in the git-ignored sources file (never in this repository).
if (-not (Test-Path $Sources)) { throw "Missing ${Sources}: copy sources.local.example to sources.local and fill it in (see README)." }
$shaLine = Select-String -Path $Sources -Pattern '^PBF_SHA256=' | Select-Object -First 1
$Sha = if ($shaLine) { $shaLine.Line.Substring(11).Trim().ToLower() } else { '' }
if ($Sha -notmatch '^[0-9a-f]{64}$') { throw 'PBF_SHA256 is empty or not 64 hex digits in the sources file. The build does not run without it (see README).' }

if (-not (Test-Path $Config)) { New-Item -ItemType File -Path $Config | Out-Null } # bind-mounted file, filled by the build

docker volume create $Volume | Out-Null
# A new volume belongs to root; hand it to the user the build runs as, with the one capability that needs.
docker run --rm --network none --user 0 --cap-drop ALL --cap-add CHOWN --security-opt no-new-privileges -v "${Volume}:/tiles" $Image chown 65534:65534 /tiles
if ($LASTEXITCODE -ne 0) { throw 'Could not prepare the volume' }

$clock = [Diagnostics.Stopwatch]::StartNew()
docker run --rm --init --name outsy-valhalla-build --network none --read-only --cap-drop ALL --security-opt no-new-privileges `
    --user 65534:65534 --tmpfs /tmp:rw,size=256m --memory $Memory --memory-swap $Memory --cpus $Threads --pids-limit 512 `
    -e "PBF_SHA256=$Sha" `
    -v "${In}:/in:ro" -v "${Volume}:/tiles" -v "$PSScriptRoot\build-in-container.sh:/build.sh:ro" `
    -v "${Config}:/export/valhalla.json" `
    $Image bash /build.sh $PbfName $Threads
$code = $LASTEXITCODE
$clock.Stop()

Write-Host ("Total wall time: {0:N0} s (exit code {1})" -f $clock.Elapsed.TotalSeconds, $code)
if ($code -eq 137) { Write-Warning "Exit 137: the container was killed, most likely out of memory (limit $Memory). Do not just retry." }
if ($code -ne 0) { exit $code }
