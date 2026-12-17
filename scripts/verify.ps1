#requires -Version 7.0
<#
.SYNOPSIS
  Mosaic 统一质量门禁：格式化检查 → go vet → archcheck → go test → 前端类型检查 → 前端构建。
.DESCRIPTION
  失败即停，逐项输出耗时与退出码，作为本地提交前与 CI 的单一入口。
  用法：
    pwsh -File scripts/verify.ps1
    pwsh -File scripts/verify.ps1 -SkipFrontend
    pwsh -File scripts/verify.ps1 -TestsOnly
#>
param(
  [switch]$SkipFrontend,
  [switch]$TestsOnly
)

$ErrorActionPreference = 'Continue'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

$steps = New-Object System.Collections.Generic.List[object]
function Invoke-Step {
  param([string]$Name, [scriptblock]$Action)
  if ($TestsOnly -and $Name -in @('gofmt', 'go vet', 'archcheck', 'vue-tsc', 'npm build')) { return }
  Write-Host "==> [$Name]"
  $sw = [System.Diagnostics.Stopwatch]::StartNew()
  & $Action
  $code = $LASTEXITCODE
  if ($null -eq $code) { $code = 0 }
  $sw.Stop()
  $ok = ($code -eq 0)
  $steps.Add([pscustomobject]@{ step = $Name; ok = $ok; exit = $code; seconds = [math]::Round($sw.Elapsed.TotalSeconds, 2) })
  $tag = if ($ok) { 'PASS' } else { 'FAIL' }
  Write-Host "<== [$tag] $Name ($([math]::Round($sw.Elapsed.TotalSeconds, 2))s)"
  if (-not $ok) {
    Write-Host "verify.ps1: step '$Name' failed with exit code $code"
    $script:failed = $true
  }
}

$failed = $false

Invoke-Step 'gofmt' {
  $files = Get-ChildItem -Path $root -Recurse -Filter *.go -File |
    Where-Object { $_.FullName -notmatch '\\(storage|vendor|node_modules|public)\\' } |
    ForEach-Object { $_.FullName }
  if (-not $files) { $global:LASTEXITCODE = 0; return }
  $unformatted = @(& gofmt -l @files 2>&1)
  if ($unformatted.Count -gt 0) {
    Write-Host 'gofmt needs formatting:'
    $unformatted | ForEach-Object { Write-Host "  $_" }
    $global:LASTEXITCODE = 1
  } else {
    $global:LASTEXITCODE = 0
  }
}
if ($failed) { exit 1 }

Invoke-Step 'go vet' { & go vet ./... }
if ($failed) { exit 1 }

Invoke-Step 'archcheck' { & go run ./scripts/archcheck }
if ($failed) { exit 1 }

Invoke-Step 'go test' { & go test ./... }
if ($failed) { exit 1 }

if (-not $SkipFrontend) {
  Invoke-Step 'vue-tsc' { & npx vue-tsc --noEmit }
  if ($failed) { exit 1 }
  Invoke-Step 'npm build' { & npm run build }
  if ($failed) { exit 1 }
}

Write-Host ""
Write-Host "=== verify summary ==="
$steps | Format-Table -AutoSize | Out-String | Write-Host
$failedCount = @($steps | Where-Object { -not $_.ok }).Count
if ($failedCount -gt 0) {
  Write-Host "VERIFY FAILED ($failedCount step(s) failed)"
  exit 1
}
Write-Host "VERIFY OK ($($steps.Count) step(s))"
exit 0