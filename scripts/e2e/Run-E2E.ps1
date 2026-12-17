#requires -Version 7.0
<#
.SYNOPSIS
  Mosaic E2E 单一入口：确定性门禁 + 真实 LLM/Gitea 冒烟。
.DESCRIPTION
  - deterministic: 运行 scripts/verify.ps1（gofmt/vet/archcheck/go test/vue-tsc/build），无需网络与大模型。
  - prep: 准备真实 LLM Provider、Agent/Team/Workflow/Docs 与状态文件（需要 storage/.llm-e2e-key）。
  - flows / custom / retry: 真实 LLM + 真实 Gitea 冒烟套件（手动/定时执行，不承载功能正确性判断）。
  - all: 依次执行 prep -> flows -> custom（需要服务与 Gitea）。
  服务器生命周期：启动前检查 8000/5173；空闲时用 npm run dev 启动独立进程，结束时只清理本次启动的进程树；已占用时复用现有服务。
#>
param(
  [ValidateSet('deterministic', 'prep', 'flows', 'custom', 'retry', 'all')]
  [string]$Suite = 'deterministic',
  [switch]$SkipFrontend,
  [switch]$StartServer
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
if (-not $root) { $root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path }
Import-Module (Join-Path $PSScriptRoot 'E2E.psm1') -Force
Initialize-E2E -Root $root

if ($Suite -eq 'deterministic') {
  $code = Invoke-DeterministicSuite -SkipFrontend:$SkipFrontend
  exit $code
}

$exit = 0
try {
  if ($StartServer) { $StartIfFree = $true } else { $StartIfFree = $false }
  Ensure-MosaicDevServer -StartIfFree:$StartIfFree
  switch ($Suite) {
    'prep' { Invoke-PrepSuite }
    'flows' { $f = Invoke-FlowsSuite; if ($f -gt 0) { $exit = 1 } }
    'custom' { $f = Invoke-CustomSuite; if ($f -gt 0) { $exit = 1 } }
    'retry' { $f = Invoke-RetrySuite; if ($f -gt 0) { $exit = 1 } }
    'all' {
      Invoke-PrepSuite
      $f = Invoke-FlowsSuite; if ($f -gt 0) { $exit = 1 }
      $f2 = Invoke-CustomSuite; if ($f2 -gt 0) { $exit = 1 }
    }
  }
}
finally {
  Stop-MosaicDevServer
}
exit $exit