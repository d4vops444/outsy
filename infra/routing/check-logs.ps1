# Checks that Valhalla's log holds no coordinates (ADR 0009). The service has no log-level setting in 3.9.3 (a "level"
# key is ignored), so what it logs can change when the image changes: run this after every image bump.
# The service must be running and healthy:  .\infra\routing\check-logs.ps1   (-Project outsy is the normal stack)
param([string]$Project = 'outsy')

$ErrorActionPreference = 'Stop'
$Root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
$Compose = Join-Path $Root 'infra\docker-compose.yml'

if (-not $env:POSTGRES_PASSWORD) { $env:POSTGRES_PASSWORD = 'unused' } # Compose needs it to read the file; not used here
$Image = @(docker compose -f $Compose --profile routing config --images valhalla)[0]
if ($Image -notmatch '^ghcr\.io/valhalla/valhalla:[0-9][0-9.]*@sha256:[0-9a-f]{64}$') { throw "Unexpected Valhalla image: '$Image'" }

docker run --rm --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges --user 65534:65534 `
    --network "${Project}_routing" -v "$PSScriptRoot\check-logs.sh:/check.sh:ro" $Image bash /check.sh
if ($LASTEXITCODE -ne 0) { throw 'Could not send the requests (is the service running? docker compose --profile routing ps valhalla)' }

$log = @(docker compose -p $Project -f $Compose --profile routing logs valhalla --no-log-prefix 2>&1) | ForEach-Object { "$_" }
# The first two points are the requests above; the third is the one the healthcheck asks about.
$leaks = @($log | Select-String -Pattern '41\.609|8\.317|41\.527|8\.832|41\.5503|8\.427').Count
$requests = @($log | Select-String -Pattern 'POST /(isochrone|locate)').Count

Write-Host "Log lines: $($log.Count); request lines: $requests; lines with a coordinate: $leaks"
if ($requests -lt 5) { throw 'Fewer than 5 request lines in the log: the check looked in the wrong place, so it proves nothing.' }
if ($leaks -gt 0) { Write-Error 'The log has coordinates. Do not use this image until you know why.'; exit 1 }
Write-Host 'OK: no coordinates in the log.'
