# Live E2E — V1.4-B vcs-push via Development Mission Run against local Gitea.
# Requires: Mosaic at :8000 (npm run dev), gitea-e2e (:13000 / SSH :12222).
# Token via env only — never commit: $env:GITEA_E2E_TOKEN = '<matea token>'
$ErrorActionPreference = 'Stop'
if (-not $env:GITEA_E2E_TOKEN) {
  Write-Error 'Set GITEA_E2E_TOKEN (matea access token). Do not commit it.'
  exit 1
}

$base = 'http://127.0.0.1:8000/api/v1'
$gitea = if ($env:GITEA_E2E_BASE) { $env:GITEA_E2E_BASE.TrimEnd('/') } else { 'http://127.0.0.1:13000' }
$owner = if ($env:GITEA_E2E_OWNER) { $env:GITEA_E2E_OWNER } else { 'matea' }
$repo = if ($env:GITEA_E2E_REPO) { $env:GITEA_E2E_REPO } else { 'mosaic-v14-e2e' }
$sshURL = if ($env:GITEA_E2E_SSH_URL) { $env:GITEA_E2E_SSH_URL } else { "ssh://git@127.0.0.1:12222/$owner/$repo.git" }
$token = $env:GITEA_E2E_TOKEN

function Invoke-Api {
  param([string]$Method, [string]$Path, [hashtable]$Body = $null, $Session, [hashtable]$ExtraHeaders = @{})
  $params = @{
    Uri = "$base$Path"
    Method = $Method
    WebSession = $Session
    Headers = $ExtraHeaders
    UseBasicParsing = $true
  }
  # PS7+: avoid GetResponseStream on HttpResponseMessage (breaks 4xx gate asserts).
  if ($PSVersionTable.PSVersion.Major -ge 7) {
    $params.SkipHttpErrorCheck = $true
  }
  if ($null -ne $Body) {
    $params.ContentType = 'application/json'
    $params.Body = ($Body | ConvertTo-Json -Depth 8 -Compress)
  }
  try {
    $resp = Invoke-WebRequest @params
  } catch {
    $status = 0
    $raw = ''
    if ($_.ErrorDetails -and $_.ErrorDetails.Message) { $raw = [string]$_.ErrorDetails.Message }
    $exResp = $_.Exception.Response
    if ($exResp) {
      try { $status = [int]$exResp.StatusCode } catch {
        try { $status = [int]$exResp.StatusCode.value__ } catch {}
      }
      if (-not $raw) {
        try {
          # .NET Framework / Windows PowerShell 5.1
          $stream = $exResp.GetResponseStream()
          if ($stream) {
            $reader = New-Object System.IO.StreamReader($stream)
            $raw = $reader.ReadToEnd()
            $reader.Dispose()
          }
        } catch {
          try {
            # PS7 HttpResponseMessage
            $raw = $exResp.Content.ReadAsStringAsync().GetAwaiter().GetResult()
          } catch {}
        }
      }
    }
    if (-not $raw) { $raw = [string]$_.Exception.Message }
    $json = $null
    try { $json = $raw | ConvertFrom-Json } catch {}
    return [pscustomobject]@{ Status = $status; Json = $json; Raw = $raw }
  }
  $json = $null
  try { $json = $resp.Content | ConvertFrom-Json } catch {}
  return [pscustomobject]@{ Status = [int]$resp.StatusCode; Json = $json; Raw = $resp.Content }
}

function OrgHeaders([string]$orgId, [string]$wsId = '') {
  $h = @{ 'X-Organization-ID' = $orgId }
  if ($wsId) { $h['X-Workspace-ID'] = $wsId }
  return $h
}

function Wait-Run {
  param($Session, $OrgId, $RunId, [int]$TimeoutSec = 90)
  $deadline = (Get-Date).AddSeconds($TimeoutSec)
  while ((Get-Date) -lt $deadline) {
    $st = Invoke-Api GET "/mission-runs/$RunId" -Session $Session -ExtraHeaders (OrgHeaders $OrgId)
    if ($st.Json.code -eq 0) {
      $status = [string]$st.Json.data.mission_run.status
      if ($status -in @('waiting_approval', 'completed', 'failed', 'cancelled')) {
        return [pscustomobject]@{ Status = $status; Raw = $st.Raw; Json = $st.Json }
      }
    }
    Start-Sleep -Milliseconds 500
  }
  throw "run $RunId did not reach terminal/approval within ${TimeoutSec}s"
}

function Add-GiteaDeployKey([string]$title, [string]$pub) {
  $body = @{ title = $title; key = $pub; read_only = $false } | ConvertTo-Json -Compress
  try {
    $resp = Invoke-WebRequest -Method Post -Uri "$gitea/api/v1/repos/$owner/$repo/keys" `
      -Headers @{ Authorization = "token $token" } -ContentType 'application/json' -Body $body -UseBasicParsing
  } catch {
    throw "gitea add key failed: $($_.Exception.Message)"
  }
  if ([int]$resp.StatusCode -ge 300) { throw "gitea add key failed: $($resp.Content)" }
}

$suffix = [guid]::NewGuid().ToString('N').Substring(0, 8)
$email = "vcs_push_$suffix@mosaic.local"
$session = New-Object Microsoft.PowerShell.Commands.WebRequestSession

Write-Host "== register =="
$reg = Invoke-Api POST '/auth/register' -Session $session -Body @{
  name = "VCS Push $suffix"; email = $email; password = 'password123'
}
if ($reg.Status -notin 200, 201 -or $reg.Json.code -ne 0) { throw "register: $($reg.Raw)" }
$orgId = [string]$reg.Json.data.bootstrap.default_organization_id
$wsId = [string]$reg.Json.data.bootstrap.default_workspace_id
Write-Host "org=$orgId ws=$wsId email=$email"

Write-Host "== mock provider =="
$mp = Invoke-Api POST '/model-providers' -Session $session -ExtraHeaders (OrgHeaders $orgId $wsId) -Body @{
  name = 'mock-default'; provider_type = 'mock'; default_model = 'mock-mosaic-1'; is_default = $true
}
if ($mp.Status -notin 200, 201 -or $mp.Json.code -ne 0) { throw "provider: $($mp.Raw)" }

Write-Host "== development project =="
$prj = Invoke-Api POST '/projects' -Session $session -ExtraHeaders (OrgHeaders $orgId $wsId) -Body @{
  workspace_id = $wsId; name = "dev-vcs-$suffix"; kind = 'development'; description = 'v14 vcs-push e2e'
}
if ($prj.Status -notin 200, 201 -or $prj.Json.code -ne 0) { throw "project: $($prj.Raw)" }
$projectId = [string]$prj.Json.data.id

Write-Host "== deploy credential =="
$dk = Invoke-Api POST '/deploy-credentials' -Session $session -ExtraHeaders (OrgHeaders $orgId $wsId) -Body @{
  scope_type = 'project'; scope_id = $projectId; name = "gitea-$suffix"
}
if ($dk.Status -notin 200, 201 -or $dk.Json.code -ne 0) { throw "deploy-cred: $($dk.Raw)" }
$dkId = [string]$dk.Json.data.id
$pub = [string]$dk.Json.data.public_key
if (-not $pub) { throw 'missing public_key' }
Add-GiteaDeployKey "mosaic-live-$suffix" $pub
Write-Host "dk=$dkId registered on gitea"

Write-Host "== project repo =="
$pr = Invoke-Api POST '/project-repos' -Session $session -ExtraHeaders (OrgHeaders $orgId $wsId) -Body @{
  project_id = $projectId; clone_url = $sshURL; deploy_credential_id = $dkId
}
if ($pr.Status -notin 200, 201 -or $pr.Json.code -ne 0) { throw "project-repo: $($pr.Raw)" }

Write-Host "== probe =="
$repoId = [string]$pr.Json.data.id
$probe = Invoke-Api POST "/project-repos/$repoId/probe" -Session $session -ExtraHeaders (OrgHeaders $orgId $wsId)
if ($probe.Status -ne 200 -or $probe.Json.code -ne 0) { throw "probe: $($probe.Raw)" }

Write-Host "== development mission =="
$sub = Invoke-Api POST '/development/team-missions' -Session $session -ExtraHeaders (OrgHeaders $orgId $wsId) -Body @{
  topic = "live vcs-push e2e $suffix"; project_id = $projectId
}
if ($sub.Status -notin 200, 202 -or $sub.Json.code -ne 0) { throw "submit: $($sub.Raw)" }
$runId = [string]$sub.Json.data.mission_run.id
$missionId = [string]$sub.Json.data.mission.id
Write-Host "run=$runId mission=$missionId"

$done = Wait-Run -Session $session -OrgId $orgId -RunId $runId -TimeoutSec 120
Write-Host "run status=$($done.Status)"
if ($done.Status -eq 'failed') { throw "mission failed: $($done.Raw)" }

if ($done.Status -eq 'waiting_approval') {
  Write-Host "== assert push blocked before approval =="
  $blocked = Invoke-Api POST "/mission-runs/$runId/vcs-push" -Session $session -ExtraHeaders (OrgHeaders $orgId $wsId)
  if ($blocked.Status -eq 200 -and $blocked.Json.code -eq 0) {
    throw "vcs-push must not succeed while waiting_approval"
  }
  $approvals = @($done.Json.data.approvals)
  if ($approvals.Count -lt 1) { throw "missing approval: $($done.Raw)" }
  $aprId = [string]$approvals[0].id
  Write-Host "== approve $aprId =="
  $apr = Invoke-Api POST "/approvals/$aprId/decide" -Session $session -ExtraHeaders (OrgHeaders $orgId $wsId) -Body @{
    decision = 'approved'; note = 'live e2e approve for push'
  }
  if ($apr.Status -ne 200 -or $apr.Json.code -ne 0) { throw "approve: $($apr.Raw)" }
  $done = Wait-Run -Session $session -OrgId $orgId -RunId $runId -TimeoutSec 30
  Write-Host "run status after approve=$($done.Status)"
}
if ($done.Status -ne 'completed') { throw "expected completed before push, got $($done.Status)" }

Write-Host "== vcs-push =="
$push = Invoke-Api POST "/mission-runs/$runId/vcs-push" -Session $session -ExtraHeaders (OrgHeaders $orgId $wsId)
if ($push.Status -ne 200 -or $push.Json.code -ne 0) { throw "vcs-push: $($push.Raw)" }
$branch = [string]$push.Json.data.branch
Write-Host "pushed branch=$branch"

try {
  $br = Invoke-WebRequest -Uri "$gitea/api/v1/repos/$owner/$repo/branches/$([uri]::EscapeDataString($branch))" `
    -Headers @{ Authorization = "token $token" } -UseBasicParsing
} catch {
  throw "gitea missing branch $branch : $($_.Exception.Message)"
}
if ([int]$br.StatusCode -ne 200) { throw "gitea missing branch $branch : $($br.Content)" }

Write-Host ""
Write-Host "PASS vcs-push E2E"
Write-Host "MISSION_URL=http://127.0.0.1:8000/missions/$missionId"
Write-Host "BRANCH=$branch"
Write-Host "GITEA_BRANCHES=$gitea/$owner/$repo/branches"
Write-Host "EMAIL=$email"
Write-Host "PASSWORD=password123"
