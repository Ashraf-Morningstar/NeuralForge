param(
    [switch]$InstallHeavyML
)
$ErrorActionPreference = 'Continue'
$ProgressPreference = 'SilentlyContinue'
$RootDir = Split-Path -Parent $PSScriptRoot
$ReportPath = Join-Path $RootDir "install_report.txt"

Write-Host "=== NeuralForge SWE + AI/ML Setup ===" -ForegroundColor Cyan

# Lightweight core Data Science + AI + SWE Python SDKs
$pyPkgs = @("numpy", "pandas", "scipy", "matplotlib", "seaborn", "scikit-learn", "fastapi", "uvicorn", "openai", "anthropic", "google-genai", "langchain", "mlflow", "onnx")
if ($InstallHeavyML) {
    $pyPkgs += @("torch", "transformers", "xgboost", "lightgbm", "chromadb", "jupyterlab")
}

$py = Get-Command python -ErrorAction SilentlyContinue
$lines = New-Object System.Collections.Generic.List[string]
$lines.Add("NeuralForge SWE + AI/ML Install Report - $(Get-Date -Format 'yyyy-MM-dd HH:mm:ss')")
$lines.Add("--------------------------------------------------------------------------------")

if ($py) {
    $installed = (& $py.Source -m pip list 2>&1 | Out-String)
    foreach ($p in $pyPkgs) {
        if ($installed -match "(?im)^$([regex]::Escape($p))\s+") {
            $lines.Add("[ALREADY_INSTALLED] Python/$p")
        } else {
            Write-Host "Installing Python package: $p..."
            & $py.Source -m pip install --user $p --quiet 2>&1 | Out-Null
            if ($LASTEXITCODE -eq 0) { $lines.Add("[INSTALLED]         Python/$p") }
            else { $lines.Add("[ERROR]             Python/$p") }
        }
    }
}

foreach ($c in @("go", "rustc", "cargo", "node", "dotnet", "docker", "kubectl", "git", "code", "g++", "Rscript", "terraform")) {
    $cmd = Get-Command $c -ErrorAction SilentlyContinue
    if ($cmd) { $lines.Add("[OK]      $c -> $($cmd.Source)") }
    else { $lines.Add("[MISSING] $c") }
}

$lines | Set-Content -Path $ReportPath -Encoding UTF8
Write-Host "Report written to $ReportPath" -ForegroundColor Green
