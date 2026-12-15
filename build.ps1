# Windows build machine only; end users do not need PowerShell or these tools.
param([string]$UpstreamDir = "$PSScriptRoot\upstream")
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$env:CGO_ENABLED = '0'
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$out = Join-Path $PSScriptRoot 'dist\GeminiMCPManager'
$dist = Split-Path -Parent $out
if (Test-Path $dist) { Remove-Item -Recurse -Force $dist }
New-Item -ItemType Directory -Force $out, "$out\runtime", "$out\gateway" | Out-Null
$commit = (git -C $UpstreamDir rev-parse HEAD).Trim()
if ($LASTEXITCODE -ne 0 -or $commit -notmatch '^[a-f0-9]{40}$') { throw 'Invalid upstream checkout' }
$nodeVersion = (node -p 'process.version').Trim()
if ($LASTEXITCODE -ne 0 -or $nodeVersion -notmatch '^v24\.\d+\.\d+$') { throw 'Build requires Node 24 LTS' }
$asset = "node-$nodeVersion-win-x64.zip"
$base = "https://nodejs.org/dist/$nodeVersion"
$nodeZip = Join-Path $dist $asset
$checksums = Join-Path $dist 'SHASUMS256.txt'
Invoke-WebRequest -Uri "$base/$asset" -OutFile $nodeZip
Invoke-WebRequest -Uri "$base/SHASUMS256.txt" -OutFile $checksums
$match = @(Get-Content $checksums | Where-Object { $_ -match "^[a-fA-F0-9]{64}\s+\*?$([regex]::Escape($asset))$" })
if ($match.Count -ne 1) { throw 'Node checksum not found or ambiguous' }
$expected = ($match[0] -split '\s+')[0]
if ((Get-FileHash $nodeZip -Algorithm SHA256).Hash -ne $expected) { throw 'Node SHA256 mismatch' }
Expand-Archive -LiteralPath $nodeZip -DestinationPath "$dist\node-temp"
$nodeRoot = "$dist\node-temp\node-$nodeVersion-win-x64"
Copy-Item "$nodeRoot\node.exe", "$nodeRoot\LICENSE" -Destination "$out\runtime"
$upstreamZip = Join-Path $dist 'upstream.zip'
git -C $UpstreamDir archive --format=zip --output=$upstreamZip $commit
if ($LASTEXITCODE -ne 0) { throw 'Upstream archive failed' }
Expand-Archive -LiteralPath $upstreamZip -DestinationPath "$out\gateway"
Copy-Item "$PSScriptRoot\runtime\launcher.mjs" "$out\gateway\launcher.mjs"
if (Test-Path "$out\gateway\.env") { throw 'Refuse to bundle an upstream .env' }
Push-Location $PSScriptRoot
try {
  go build -trimpath -ldflags '-H=windowsgui -s -w' -o "$out\GeminiMCPManager.exe" ./cmd/manager
  if ($LASTEXITCODE -ne 0) { throw 'GUI build failed' }
  go build -trimpath -ldflags '-s -w' -o "$out\gemini-mcp-bridge.exe" ./cmd/bridge
  if ($LASTEXITCODE -ne 0) { throw 'Bridge build failed' }
} finally { Pop-Location }
Copy-Item "$PSScriptRoot\README.md", "$PSScriptRoot\UI-ACCEPTANCE.md", "$PSScriptRoot\AGENTS-SETUP.md", "$PSScriptRoot\LICENSE" -Destination $out
$upstreamVersion = (Get-Content "$out\gateway\package.json" -Raw | ConvertFrom-Json).version
@("Manager=0.5.0", "UpstreamCommit=$commit", "UpstreamVersion=$upstreamVersion", "Node=$nodeVersion", "NodeZipSHA256=$expected", "Go=$(go version)") | Set-Content "$out\BUILDINFO.txt" -Encoding utf8
# Actual bundled gateway, without credentials or generation calls. Do not release on failure.
$report = "$out\SMOKE-TEST.txt"
$p = Start-Process -FilePath "$out\GeminiMCPManager.exe" -ArgumentList @('--smoke-test', ('"' + $report + '"')) -Wait -PassThru
if (Test-Path $report) { Get-Content $report }
if ($p.ExitCode -ne 0 -or !(Test-Path $report) -or !(Select-String -Path $report -Pattern '^PASS:')) { throw 'Bundled gateway smoke test failed' }
$bridgeVersion = & "$out\gemini-mcp-bridge.exe" -version
if ($LASTEXITCODE -ne 0 -or $bridgeVersion -ne '0.1.0') { throw 'Bridge executable smoke failed' }
# No downloads or installation occur at end-user startup.
$zip = Join-Path $dist 'GeminiMCPManager-windows-x64.zip'
Compress-Archive -Path $out -DestinationPath $zip -CompressionLevel Optimal
$hash = (Get-FileHash $zip -Algorithm SHA256).Hash.ToLowerInvariant()
"$hash  GeminiMCPManager-windows-x64.zip" | Set-Content "$zip.sha256" -Encoding ascii
Write-Host "Built $zip"
