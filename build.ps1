# Windows build machine only; end users do not need PowerShell or these tools.
param([string]$UpstreamDir = "$PSScriptRoot\upstream", [string]$AddonDir = "$PSScriptRoot\antigravity-upstream")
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
Copy-Item "$PSScriptRoot\runtime\launcher.mjs", "$PSScriptRoot\runtime\oauth-observer.mjs" -Destination "$out\gateway"
if (Test-Path "$out\gateway\.env") { throw 'Refuse to bundle an upstream .env' }
Push-Location $PSScriptRoot
try {
  go build -trimpath -ldflags '-H=windowsgui -s -w' -o "$out\GeminiMCPManager.exe" ./cmd/manager
  if ($LASTEXITCODE -ne 0) { throw 'GUI build failed' }
  go build -trimpath -ldflags '-s -w' -o "$out\gemini-mcp-bridge.exe" ./cmd/bridge
  if ($LASTEXITCODE -ne 0) { throw 'Bridge build failed' }
} finally { Pop-Location }
Copy-Item "$PSScriptRoot\README.md", "$PSScriptRoot\UI-ACCEPTANCE.md", "$PSScriptRoot\AGENTS-SETUP.md", "$PSScriptRoot\ANTIGRAVITY-SETUP.md", "$PSScriptRoot\LICENSE" -Destination $out
# Build optional Antigravity addon from the checked-out upstream; never download at app startup.
$addonCommit = (git -C $AddonDir rev-parse HEAD).Trim()
if ($LASTEXITCODE -ne 0 -or $addonCommit -notmatch '^[a-f0-9]{40}$') { throw 'Invalid addon checkout' }
$addonZip = Join-Path $dist 'addon-source.zip'
git -C $AddonDir archive --format=zip --output=$addonZip $addonCommit
if ($LASTEXITCODE -ne 0) { throw 'Addon archive failed' }
Expand-Archive -LiteralPath $addonZip -DestinationPath "$out\addon"
if (Test-Path "$out\addon\.env") { throw 'Refuse to bundle an addon .env' }
Push-Location "$out\addon"
try {
  $env:NODE_OPTIONS = $null
  $env:NODE_PATH = $null
  npm ci --ignore-scripts --include=dev
  if ($LASTEXITCODE -ne 0) { throw 'Addon dependency install failed' }
  npm run build
  if ($LASTEXITCODE -ne 0) { throw 'Addon build failed' }
  npm test
  if ($LASTEXITCODE -ne 0) { throw 'Addon upstream test failed' }
  # Required ASAR packer is a devDependency; do not npm prune --omit=dev.
  foreach ($file in @('LICENSE','dist/desktop.js','scripts/deploy.mjs','scripts/ide.mjs','scripts/desktop-service.mjs','node_modules/@electron/asar/package.json')) {
    if (!(Test-Path -LiteralPath $file -PathType Leaf)) { throw "Missing addon file: $file" }
  }
  & "$out\runtime\node.exe" scripts/deploy.mjs --help
  if ($LASTEXITCODE -ne 0) { throw 'Bundled addon CLI failed' }
} finally { Pop-Location }
$addonVersion = (Get-Content "$out\addon\package.json" -Raw | ConvertFrom-Json).version
$upstreamVersion = (Get-Content "$out\gateway\package.json" -Raw | ConvertFrom-Json).version
@("Manager=0.6.2", "AddonCommit=$addonCommit", "AddonVersion=$addonVersion", "UpstreamCommit=$commit", "UpstreamVersion=$upstreamVersion", "Node=$nodeVersion", "NodeZipSHA256=$expected", "Go=$(go version)") | Set-Content "$out\BUILDINFO.txt" -Encoding utf8
# Actual bundled gateway, without credentials or generation calls. Do not release on failure.
$report = "$out\SMOKE-TEST.txt"
$p = Start-Process -FilePath "$out\GeminiMCPManager.exe" -ArgumentList @('--smoke-test', ('"' + $report + '"')) -Wait -PassThru
if (Test-Path $report) { Get-Content $report }
if ($p.ExitCode -ne 0 -or !(Test-Path $report) -or !(Select-String -Path $report -Pattern '^PASS:')) { throw 'Bundled gateway smoke test failed' }
$bridgeVersion = & "$out\gemini-mcp-bridge.exe" -version
if ($LASTEXITCODE -ne 0 -or $bridgeVersion -ne '0.1.0') { throw 'Bridge executable smoke failed' }
# No downloads or installation occur at end-user startup.
$zip = Join-Path $dist 'GeminiMCPManager-windows-x64.zip'
# bsdtar preserves hidden files and handles large dependency trees better than Compress-Archive.
& tar.exe -a -c -f $zip -C $dist GeminiMCPManager
if ($LASTEXITCODE -ne 0) { throw 'Portable ZIP failed' }
# Verify expected files are present in the actual archive.
$entries = @(tar.exe -tf $zip)
if ($LASTEXITCODE -ne 0) { throw 'ZIP listing failed' }
foreach ($entry in @('GeminiMCPManager/GeminiMCPManager.exe','GeminiMCPManager/runtime/node.exe','GeminiMCPManager/gateway/oauth-observer.mjs','GeminiMCPManager/addon/scripts/deploy.mjs','GeminiMCPManager/addon/node_modules/@electron/asar/package.json')) {
  if ($entries -notcontains $entry) { throw "Missing ZIP entry: $entry" }
}
$hash = (Get-FileHash $zip -Algorithm SHA256).Hash.ToLowerInvariant()
"$hash  GeminiMCPManager-windows-x64.zip" | Set-Content "$zip.sha256" -Encoding ascii
Write-Host "Built $zip"
