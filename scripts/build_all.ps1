param([string]$Version = "1.0.0")
$ErrorActionPreference = 'Stop'
$RootDir = Split-Path -Parent $PSScriptRoot
$OutDir = Join-Path $RootDir "releases"
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null

$targets = @(
    @{ GOOS = "windows"; GOARCH = "amd64"; Out = "neuralforge-v$Version-windows-amd64.exe" },
    @{ GOOS = "windows"; GOARCH = "arm64"; Out = "neuralforge-v$Version-windows-arm64.exe" },
    @{ GOOS = "darwin";  GOARCH = "amd64"; Out = "neuralforge-v$Version-macos-amd64" },
    @{ GOOS = "darwin";  GOARCH = "arm64"; Out = "neuralforge-v$Version-macos-arm64" },
    @{ GOOS = "linux";   GOARCH = "amd64"; Out = "neuralforge-v$Version-linux-amd64" },
    @{ GOOS = "linux";   GOARCH = "arm64"; Out = "neuralforge-v$Version-linux-arm64" }
)

Push-Location $RootDir
try {
    foreach ($t in $targets) {
        $env:GOOS = $t.GOOS; $env:GOARCH = $t.GOARCH; $env:CGO_ENABLED = "0"
        $dest = Join-Path $OutDir $t.Out
        Write-Host "Building $($t.Out)..." -ForegroundColor Cyan
        & go build -ldflags="-s -w" -o $dest .
        if ($LASTEXITCODE -ne 0) { throw "go build failed for $($t.Out)" }
    }
} finally {
    Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue
    Pop-Location
}

$sums = Join-Path $OutDir "SHA256SUMS.txt"
Get-ChildItem $OutDir -File | Where-Object { $_.Name -ne "SHA256SUMS.txt" } | ForEach-Object {
    "$((Get-FileHash $_.FullName -Algorithm SHA256).Hash.ToLower())  $($_.Name)"
} | Set-Content -Path $sums -Encoding ASCII

Get-ChildItem $OutDir -File | Select-Object Name, Length | Format-Table -AutoSize
$global:LASTEXITCODE = 0
exit 0
