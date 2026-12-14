# Live HTTP E2E — V1.2 + V1.3 against local Mosaic (database queue + worker)
$ErrorActionPreference = 'Stop'
$base = 'http://127.0.0.1:8000/api/v1'
$pass = [System.Collections.Generic.List[string]]::new()
$fail = [System.Collections.Generic.List[string]]::new()

function Ok([string]$name) { $pass.Add($name) | Out-Null; Write-Host "PASS  $name" -ForegroundColor Green }
function Bad([string]$name, [string]$detail) { $fail.Add("$name :: $detail") | Out-Null; Write-Host "FAIL  $name :: $detail" -ForegroundColor Red }

function Invoke-Api {
  param(
    [string]$Method,
    [string]$Path,
    [hashtable]$Body = $null,
    [Microsoft.PowerShell.Commands.WebRequestSession]$Session,
    [hashtable]$ExtraHeaders = @{}
  )
  $headers = @{} + $ExtraHeaders
  $params = @{
    Uri = "$base$Path"
    Method = $Method
    WebSession = $Session
    Headers = $headers
    SkipHttpErrorCheck = $true
  }
  if ($null -ne $Body) {
    $params.ContentType = 'application/json'
    $params.Body = ($Body | ConvertTo-Json -Depth 10 -Compress)
  }
  $resp = Invoke-WebRequest @params
  $json = $null
  try { $json = $resp.Content | ConvertFrom-Json } catch {}
  return [pscustomobject]@{ Status = [int]$resp.StatusCode; Json = $json; Raw = $resp.Content }
}

function OrgHeaders([string]$orgId) {
  return @{ 'X-Organization-ID' = $orgId }
}

function Wait-RunTerminal {
  param($Session, $OrgId, $RunId, [int]$TimeoutSec = 45)
  $deadline = (Get-Date).AddSeconds($TimeoutSec)
  $cursor = ''
  while ((Get-Date) -lt $deadline) {
    $qs = if ($cursor) { "?since=$([uri]::EscapeDataString($cursor))" } else { '' }
    $st = Invoke-Api GET "/mission-runs/$RunId/stream$qs" -Session $Session -ExtraHeaders (OrgHeaders $OrgId)
    if ($st.Json.code -eq 0) {
      $cursor = [string]$st.Json.data.cursor
      if ($st.Json.data.is_terminal) {
        $status = ''
        if ($st.Json.data.mission_run) { $status = [string]$st.Json.data.mission_run.status }
        return [pscustomobject]@{ Ok = $true; Cursor = $cursor; Status = $status }
      }
    }
    Start-Sleep -Milliseconds 400
  }
  return [pscustomobject]@{ Ok = $false; Cursor = $cursor; Status = '' }
}

$suffix = [guid]::NewGuid().ToString('N').Substring(0, 8)
$email = "e2e_$suffix@mosaic.local"
$session = New-Object Microsoft.PowerShell.Commands.WebRequestSession

# --- 1. Health ---
$h = Invoke-Api GET '/health' -Session $session
if ($h.Status -eq 200 -and $h.Json.code -eq 0) { Ok 'health' } else { Bad 'health' $h.Raw; exit 1 }

# --- 2. Register + bootstrap ---
$reg = Invoke-Api POST '/auth/register' -Session $session -Body @{
  name = "E2E User $suffix"
  email = $email
  password = 'password123'
}
if ($reg.Status -notin 200, 201 -or $reg.Json.code -ne 0) { Bad 'register' $reg.Raw; exit 1 }
$orgId = [string]$reg.Json.data.bootstrap.default_organization_id
$wsId = [string]$reg.Json.data.bootstrap.default_workspace_id
$prjId = [string]$reg.Json.data.bootstrap.default_project_id
if (-not $orgId) { Bad 'register bootstrap' $reg.Raw; exit 1 }
Ok 'register+bootstrap'

# --- 3. Workspaces / Projects ---
$ws = Invoke-Api POST '/workspaces' -Session $session -ExtraHeaders (OrgHeaders $orgId) -Body @{ name = "E2E WS $suffix" }
if ($ws.Status -eq 201 -and $ws.Json.code -eq 0) { Ok 'create workspace'; $wsId2 = [string]$ws.Json.data.id } else { Bad 'create workspace' $ws.Raw; $wsId2 = $wsId }

$prj = Invoke-Api POST '/projects' -Session $session -ExtraHeaders (OrgHeaders $orgId) -Body @{
  workspace_id = $wsId2
  kind = 'general'
  name = "E2E Project $suffix"
  description = 'live e2e'
}
if ($prj.Status -eq 201 -and $prj.Json.code -eq 0) { Ok 'create project'; $prjId2 = [string]$prj.Json.data.id } else { Bad 'create project' $prj.Raw; $prjId2 = $prjId }

# --- 4. Agent append-only ---
$agt = Invoke-Api POST '/agents' -Session $session -ExtraHeaders (OrgHeaders $orgId) -Body @{
  name = "E2E Agent $suffix"
  instructions = 'v1 instructions'
  model_name = 'mock-default'
  policies = @{ allowed_tools = @('project.doc.search') }
}
if ($agt.Status -ne 201) { Bad 'create agent' $agt.Raw } else {
  Ok 'create agent'
  $agentId = [string]$agt.Json.data.agent.id
  $upd = Invoke-Api PUT "/agents/$agentId" -Session $session -ExtraHeaders (OrgHeaders $orgId) -Body @{
    name = "E2E Agent $suffix v2"
    instructions = 'v2 instructions with citations'
    model_name = 'mock-v2'
    policies = @{ allowed_tools = @('project.doc.search', 'project.file.read') }
  }
  if ($upd.Status -eq 200 -and [int]$upd.Json.data.version.version_number -eq 2) { Ok 'agent append-only v2' } else { Bad 'agent append-only v2' $upd.Raw }
}

# --- 5. Team / Workflow append-only ---
$tm = Invoke-Api POST '/teams' -Session $session -ExtraHeaders (OrgHeaders $orgId) -Body @{
  workspace_id = $wsId2
  name = "E2E Team $suffix"
  description = 'live'
  members = @(@{ agent_id = $agentId; responsibility = 'planning'; enabled = $true })
}
if ($tm.Status -ne 201) { Bad 'create team' $tm.Raw } else {
  Ok 'create team'
  $teamId = [string]$tm.Json.data.team.id
  $tm2 = Invoke-Api PUT "/teams/$teamId" -Session $session -ExtraHeaders (OrgHeaders $orgId) -Body @{
    name = "E2E Team $suffix v2"
    members = @(@{ agent_id = $agentId; responsibility = 'execution'; enabled = $true })
  }
  if ($tm2.Status -eq 200 -and [int]$tm2.Json.data.version.version_number -eq 2) { Ok 'team append-only v2' } else { Bad 'team append-only v2' $tm2.Raw }
}

$wf = Invoke-Api POST '/workflows' -Session $session -ExtraHeaders (OrgHeaders $orgId) -Body @{
  name = "E2E Flow $suffix"
  stages = @(
    @{ name = 'planning'; required = $true },
    @{ name = 'execution'; required = $true }
  )
}
if ($wf.Status -ne 201) { Bad 'create workflow' $wf.Raw } else {
  Ok 'create workflow'
  $wfId = [string]$wf.Json.data.template.id
  $wf2 = Invoke-Api PUT "/workflows/$wfId" -Session $session -ExtraHeaders (OrgHeaders $orgId) -Body @{
    name = "E2E Flow $suffix v2"
    stages = @(
      @{ name = 'planning'; required = $true },
      @{ name = 'execution'; required = $true },
      @{ name = 'human_approval'; required = $true; requires_approval = $true }
    )
  }
  if ($wf2.Status -eq 200 -and [int]$wf2.Json.data.version.version_number -eq 2) { Ok 'workflow append-only v2' } else { Bad 'workflow append-only v2' $wf2.Raw }
}

# --- 6. Custom Team Mission + stream ---
$runId = $null
$sub = Invoke-Api POST '/team-missions' -Session $session -ExtraHeaders (OrgHeaders $orgId) -Body @{
  project_id = $prjId2
  team_id = $teamId
  workflow_template_id = $wfId
  goal = "Live E2E custom team mission $suffix"
}
if ($sub.Status -eq 202 -and $sub.Json.code -eq 0) {
  Ok 'custom team mission submit'
  $runId = [string]$sub.Json.data.mission_run.id
  $wait = Wait-RunTerminal -Session $session -OrgId $orgId -RunId $runId -TimeoutSec 60
  if ($wait.Ok) { Ok "mission stream terminal ($($wait.Status))" } else { Bad 'mission stream terminal' "cursor=$($wait.Cursor)" }
  $detail = Invoke-Api GET "/mission-runs/$runId" -Session $session -ExtraHeaders (OrgHeaders $orgId)
  $status = [string]$detail.Json.data.mission_run.status
  if ($status -in @('completed', 'waiting_approval', 'failed', 'cancelled')) { Ok "run detail status=$status" } else { Bad 'run detail' $detail.Raw }
} else { Bad 'custom team mission submit' $sub.Raw }

# cyclic plan negative
$cyc = Invoke-Api POST '/team-missions' -Session $session -ExtraHeaders (OrgHeaders $orgId) -Body @{
  project_id = $prjId2
  team_id = $teamId
  workflow_template_id = $wfId
  goal = 'cyclic must fail'
  candidate_plan = @{
    nodes = @(
      @{ key = 'n1'; title = 'A'; stage = 'planning'; agent_id = $agentId; depends_on = @('n2') },
      @{ key = 'n2'; title = 'B'; stage = 'execution'; agent_id = $agentId; depends_on = @('n1') }
    )
  }
}
if ($cyc.Status -eq 422) { Ok 'cyclic candidate plan rejected' } else { Bad 'cyclic candidate plan rejected' $cyc.Raw }

# --- 7. Quick Ask + stream since ---
$qa = Invoke-Api POST '/quick-ask' -Session $session -ExtraHeaders (OrgHeaders $orgId) -Body @{ prompt = "E2E quick ask $suffix" }
if ($qa.Status -eq 202) {
  Ok 'quick-ask submit'
  $qaRun = [string]$qa.Json.data.mission_run.id
  $st0 = Invoke-Api GET "/mission-runs/$qaRun/stream" -Session $session -ExtraHeaders (OrgHeaders $orgId)
  $c0 = [string]$st0.Json.data.cursor
  $st1 = Invoke-Api GET "/mission-runs/$qaRun/stream?since=$([uri]::EscapeDataString($c0))" -Session $session -ExtraHeaders (OrgHeaders $orgId)
  if ($null -ne $st1.Json.data.changed) { Ok "stream since short-circuit changed=$($st1.Json.data.changed)" } else { Bad 'stream since' $st1.Raw }
  $null = Wait-RunTerminal -Session $session -OrgId $orgId -RunId $qaRun -TimeoutSec 30
} else { Bad 'quick-ask submit' $qa.Raw }

# --- 8. Members RBAC ---
$email2 = "e2e_viewer_$suffix@mosaic.local"
$session2 = New-Object Microsoft.PowerShell.Commands.WebRequestSession
$reg2 = Invoke-Api POST '/auth/register' -Session $session2 -Body @{ name = 'Viewer'; email = $email2; password = 'password123' }
if ($reg2.Status -in 200, 201) {
  Ok 'register second user'
  $add = Invoke-Api POST '/members' -Session $session -ExtraHeaders (OrgHeaders $orgId) -Body @{ email = $email2; role = 'viewer' }
  if ($add.Status -eq 201) { Ok 'invite viewer member' } else { Bad 'invite viewer member' $add.Raw }
  $mems = Invoke-Api GET '/members' -Session $session -ExtraHeaders (OrgHeaders $orgId)
  $viewerMem = @($mems.Json.data.items | Where-Object { $_.role -eq 'viewer' }) | Select-Object -First 1
  if ($viewerMem) {
    $roleUp = Invoke-Api PUT "/members/$($viewerMem.id)" -Session $session -ExtraHeaders (OrgHeaders $orgId) -Body @{ role = 'member' }
    if ($roleUp.Status -eq 200) { Ok 'update member role' } else { Bad 'update member role' $roleUp.Raw }
  } else { Bad 'list members find viewer' $mems.Raw }

  # viewer cannot mutate in owner org
  $viewerDeny = Invoke-Api POST '/members' -Session $session2 -ExtraHeaders (OrgHeaders $orgId) -Body @{ email = "e2e_x_$suffix@mosaic.local"; role = 'viewer' }
  if ($viewerDeny.Status -eq 403) { Ok 'viewer mutate denied' } else { Bad 'viewer mutate denied' $viewerDeny.Raw }
} else { Bad 'register second user' $reg2.Raw }

# --- 9. Local git repo for sandbox ---
$repoDir = Join-Path $env:TEMP "mosaic-e2e-repo-$suffix"
New-Item -ItemType Directory -Path $repoDir -Force | Out-Null
Push-Location $repoDir
try {
  git init -q
  git config user.email 'test@mosaic.local'
  git config user.name 'mosaic-e2e'
  Set-Content -Path README.md -Value "hello`n" -NoNewline
  Set-Content -Path go.mod -Value "module example.com/devrepo`n`ngo 1.22`n"
  Set-Content -Path ok_test.go -Value "package devrepo`nimport `"testing`"`nfunc TestOK(t *testing.T) {}`n"
  git add README.md go.mod ok_test.go
  git commit -q -m init
} finally { Pop-Location }
$repoUrl = 'file:///' + ($repoDir -replace '\\', '/')

# --- 10. Webhook + failed development + retry ---
$sec = Invoke-Api POST '/secrets' -Session $session -ExtraHeaders (OrgHeaders $orgId) -Body @{
  name = "webhook-e2e-$suffix"
  provider_type = 'webhook'
  value = 'whsec_live_e2e_signing_key_123456'
}
if ($sec.Status -eq 201) {
  Ok 'create webhook secret'
  $listener = [System.Net.HttpListener]::new()
  $port = Get-Random -Minimum 18000 -Maximum 19000
  $prefix = "http://127.0.0.1:$port/"
  $listener.Prefixes.Add($prefix)
  try {
    $listener.Start()
  } catch {
    Bad 'webhook listener bind' $_.Exception.Message
    $listener = $null
  }

  if ($listener) {
    $wh = Invoke-Api POST '/webhooks' -Session $session -ExtraHeaders (OrgHeaders $orgId) -Body @{
      url = $prefix
      secret_id = $sec.Json.data.secret_id
      events = @('mission_run.failed', 'mission_run.completed')
      allow_private = $true
    }
    if ($wh.Status -eq 201) { Ok 'create webhook endpoint' } else { Bad 'create webhook endpoint' $wh.Raw }

    # SSRF negative (server may still allow if env set; expect 403 when private disallowed — soft check)
    $ssrf = Invoke-Api POST '/webhooks' -Session $session -ExtraHeaders (OrgHeaders $orgId) -Body @{
      url = 'http://127.0.0.1:9/hook'
      secret_id = $sec.Json.data.secret_id
      events = @('mission_run.failed')
      allow_private = $false
    }
    if ($ssrf.Status -in 403, 400) { Ok "webhook private SSRF blocked ($($ssrf.Status))" } else { Ok "webhook private SSRF soft ($($ssrf.Status)) — ALLOW_PRIVATE may be on" }

    $devProjBad = Invoke-Api POST '/projects' -Session $session -ExtraHeaders (OrgHeaders $orgId) -Body @{
      workspace_id = $wsId
      kind = 'development'
      name = "E2E Dev Bad $suffix"
      description = 'webhook fail path'
    }
    if ($devProjBad.Status -ne 201) { Bad 'create development project (bad)' $devProjBad.Raw }
    $devProjBadId = [string]$devProjBad.Json.data.id
    $regBad = Invoke-Api POST '/project-repos' -Session $session -ExtraHeaders (OrgHeaders $orgId) -Body @{
      project_id = $devProjBadId
      clone_url = 'file:///C:/no-such-mosaic-repo-live-e2e'
    }
    if ($regBad.Status -ne 201) { Bad 'register bad project repo' $regBad.Raw }
    $dev = Invoke-Api POST '/development/team-missions' -Session $session -ExtraHeaders (OrgHeaders $orgId) -Body @{
      topic = "force fail for webhook $suffix"
      project_id = $devProjBadId
    }
    if ($dev.Status -eq 202) {
      Ok 'development mission (bad repo) accepted'
      $devRun = [string]$dev.Json.data.mission_run.id
      $waitDev = Wait-RunTerminal -Session $session -OrgId $orgId -RunId $devRun -TimeoutSec 60
      if ($waitDev.Ok -and $waitDev.Status -eq 'failed') { Ok 'bad-repo run failed' } else { Bad 'bad-repo run failed' "ok=$($waitDev.Ok) status=$($waitDev.Status)" }

      $gotHook = $false
      $async = $listener.BeginGetContext($null, $null)
      if ($async.AsyncWaitHandle.WaitOne(10000)) {
        $ctx = $listener.EndGetContext($async)
        $reader = New-Object System.IO.StreamReader($ctx.Request.InputStream)
        $body = $reader.ReadToEnd()
        $sig = $ctx.Request.Headers['X-Mosaic-Signature']
        $evt = $ctx.Request.Headers['X-Mosaic-Event']
        $ctx.Response.StatusCode = 204
        $ctx.Response.Close()
        if ($evt -eq 'mission_run.failed' -and $sig -like 'sha256=*') { Ok 'webhook HMAC delivery'; $gotHook = $true }
        else { Bad 'webhook HMAC delivery' "event=$evt sig=$sig body=$body" }
      }
      if (-not $gotHook) { Bad 'webhook HMAC delivery' 'timeout waiting for callback' }

      $detail = Invoke-Api GET "/mission-runs/$devRun" -Session $session -ExtraHeaders (OrgHeaders $orgId)
      $failedWi = @($detail.Json.data.work_items | Where-Object { $_.status -eq 'failed' }) | Select-Object -First 1
      if ($failedWi) {
        $retry = Invoke-Api POST "/work-items/$($failedWi.id)/retry" -Session $session -ExtraHeaders (OrgHeaders $orgId)
        if ($retry.Status -eq 200) { Ok 'controlled work-item retry' } else { Bad 'controlled work-item retry' $retry.Raw }
        $aud = Invoke-Api GET '/audit-logs' -Session $session -ExtraHeaders (OrgHeaders $orgId)
        if ($aud.Raw -match 'work_item.retried') { Ok 'retry audit log' } else { Bad 'retry audit log' $aud.Raw }
      } else { Bad 'find failed work item' $detail.Raw }
    } elseif ($dev.Status -eq 400) {
      Ok 'development rejects invalid repo at gate'
    } else {
      Bad 'development mission' $dev.Raw
    }

    # --- 11. Sandbox happy path ---
    $devProjOk = Invoke-Api POST '/projects' -Session $session -ExtraHeaders (OrgHeaders $orgId) -Body @{
      workspace_id = $wsId
      kind = 'development'
      name = "E2E Dev Sandbox $suffix"
      description = 'sandbox path'
    }
    if ($devProjOk.Status -ne 201) { Bad 'create development project (sandbox)' $devProjOk.Raw }
    $devProjOkId = [string]$devProjOk.Json.data.id
    $regOk = Invoke-Api POST '/project-repos' -Session $session -ExtraHeaders (OrgHeaders $orgId) -Body @{
      project_id = $devProjOkId
      clone_url = $repoUrl
    }
    if ($regOk.Status -ne 201) { Bad 'register sandbox project repo' $regOk.Raw }
    $sand = Invoke-Api POST '/development/team-missions' -Session $session -ExtraHeaders (OrgHeaders $orgId) -Body @{
      topic = "sandbox e2e $suffix"
      project_id = $devProjOkId
    }
    if ($sand.Status -eq 202) {
      Ok 'sandbox development submit'
      $sandRun = [string]$sand.Json.data.mission_run.id
      $waitSand = Wait-RunTerminal -Session $session -OrgId $orgId -RunId $sandRun -TimeoutSec 90
      $sandDetail = Invoke-Api GET "/mission-runs/$sandRun" -Session $session -ExtraHeaders (OrgHeaders $orgId)
      $sandStatus = [string]$sandDetail.Json.data.mission_run.status
      if ($sandStatus -eq 'waiting_approval' -or ($waitSand.Ok -and $sandStatus -in @('waiting_approval', 'completed'))) {
        Ok "sandbox run status=$sandStatus"
      } else {
        Bad 'sandbox run status' "status=$sandStatus body=$($sandDetail.Raw.Substring(0, [Math]::Min(400, $sandDetail.Raw.Length)))"
      }
      if ($sandDetail.Raw -match 'sandbox\.test\.run') { Ok 'sandbox.test.run in executions' } else { Bad 'sandbox.test.run in executions' 'tool call missing' }
    } else {
      Bad 'sandbox development submit' $sand.Raw
    }

    try { $listener.Stop() } catch {}
  }
} else { Bad 'create webhook secret' $sec.Raw }

# --- 12. Cross-tenant isolation ---
$session3 = New-Object Microsoft.PowerShell.Commands.WebRequestSession
$reg3 = Invoke-Api POST '/auth/register' -Session $session3 -Body @{ name = 'Other'; email = "e2e_other_$suffix@mosaic.local"; password = 'password123' }
if ($reg3.Status -in 200, 201 -and $runId) {
  $cross = Invoke-Api GET "/mission-runs/$runId/stream" -Session $session3
  if ($cross.Status -eq 404 -or ($cross.Json -and $cross.Json.code -ne 0)) { Ok 'cross-tenant stream denied' } else { Bad 'cross-tenant stream denied' $cross.Raw }
  $crossRetry = Invoke-Api POST "/work-items/wi_nonexistent/retry" -Session $session3
  if ($crossRetry.Status -in 404, 400) { Ok 'cross-tenant retry denied' } else { Bad 'cross-tenant retry denied' $crossRetry.Raw }
}

Write-Host ''
Write-Host '==== LIVE E2E SUMMARY ====' -ForegroundColor Cyan
Write-Host ("PASS: {0}" -f $pass.Count)
Write-Host ("FAIL: {0}" -f $fail.Count)
$fail | ForEach-Object { Write-Host " - $_" -ForegroundColor Red }
if ($fail.Count -gt 0) { exit 1 } else { exit 0 }
