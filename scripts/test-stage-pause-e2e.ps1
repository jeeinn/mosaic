# Live E2E — Stage pause / continue / followup / redo / cancel (2026-12-16 decision)
# Against local Mosaic at :8000. Produces structured PASS/FAIL lines for the test report.
$ErrorActionPreference = 'Continue'
# Bypass system proxy for localhost (MITM proxy otherwise breaks local HTTP)
$env:NO_PROXY = '*'; $env:no_proxy = '*'
$env:HTTP_PROXY = ''; $env:HTTPS_PROXY = ''; $env:http_proxy = ''; $env:https_proxy = ''
$base = 'http://127.0.0.1:8000/api/v1'
$results = @()

function Invoke-Api {
  param([string]$Method, [string]$Path, [hashtable]$Body = $null, $Session, [hashtable]$ExtraHeaders = @{})
  $params = @{
    Uri = "$base$Path"; Method = $Method; WebSession = $Session
    Headers = $ExtraHeaders; UseBasicParsing = $true
  }
  if ($PSVersionTable.PSVersion.Major -ge 7) { $params.SkipHttpErrorCheck = $true }
  if ($null -ne $Body) {
    $params.ContentType = 'application/json'
    $params.Body = ($Body | ConvertTo-Json -Depth 10 -Compress)
  }
  try { $resp = Invoke-WebRequest @params }
  catch {
    $status = 0; $raw = ''
    if ($_.ErrorDetails -and $_.ErrorDetails.Message) { $raw = [string]$_.ErrorDetails.Message }
    $exResp = $_.Exception.Response
    if ($exResp) { try { $status = [int]$exResp.StatusCode } catch {} }
    if (-not $raw) { $raw = [string]$_.Exception.Message }
    $json = $null; try { $json = $raw | ConvertFrom-Json } catch {}
    return [pscustomobject]@{ Status = $status; Json = $json; Raw = $raw }
  }
  $json = $null; try { $json = $resp.Content | ConvertFrom-Json } catch {}
  return [pscustomobject]@{ Status = [int]$resp.StatusCode; Json = $json; Raw = $resp.Content }
}

function Record([string]$case, [bool]$pass, [string]$detail) {
  $script:results += [pscustomobject]@{ Case = $case; Pass = $pass; Detail = $detail }
  $tag = if ($pass) { 'PASS' } else { 'FAIL' }
  Write-Output "[$tag] $case :: $detail"
}

function OrgHeaders([string]$orgId, [string]$wsId = '') {
  $h = @{ 'X-Organization-ID' = $orgId }
  if ($wsId) { $h['X-Workspace-ID'] = $wsId }
  return $h
}

function Wait-Run($Session, $OrgId, $RunId, [string[]]$Targets, [int]$TimeoutSec = 60, [string]$ChangedPwiFrom = '') {
  $deadline = (Get-Date).AddSeconds($TimeoutSec)
  while ((Get-Date) -lt $deadline) {
    $st = Invoke-Api GET "/mission-runs/$RunId" -Session $Session -ExtraHeaders (OrgHeaders $OrgId)
    if ($st.Json.code -eq 0) {
      $status = [string]$st.Json.data.mission_run.status
      if ($status -in $Targets) {
        if ([string]::IsNullOrEmpty($ChangedPwiFrom) -or $status -ne 'paused') {
          return [pscustomobject]@{ Status = $status; Json = $st.Json; Raw = $st.Raw }
        }
        $curPwi = [string]$st.Json.data.pause_work_item_id
        if (-not [string]::IsNullOrEmpty($curPwi) -and $curPwi -ne $ChangedPwiFrom) {
          return [pscustomobject]@{ Status = $status; Json = $st.Json; Raw = $st.Raw }
        }
      }
    }
    Start-Sleep -Milliseconds 400
  }
  return [pscustomobject]@{ Status = 'TIMEOUT'; Json = $null; Raw = '' }
}

$suffix = [guid]::NewGuid().ToString('N').Substring(0, 8)
$email = "stagepause_$suffix@mosaic.local"
$session = New-Object Microsoft.PowerShell.Commands.WebRequestSession
Write-Output "=== E2E suffix=$suffix email=$email ==="

# --- Setup: register + mock provider + agent ---
$reg = Invoke-Api POST '/auth/register' -Session $session -Body @{ name = "StagePause $suffix"; email = $email; password = 'password123' }
$orgId = [string]$reg.Json.data.bootstrap.default_organization_id
$wsId = [string]$reg.Json.data.bootstrap.default_workspace_id
$prjId = [string]$reg.Json.data.bootstrap.default_project_id
Record 'SETUP register' ($reg.Status -in 200,201 -and $orgId -like 'org_*') "status=$reg.Status org=$orgId prj=$prjId"
$h = OrgHeaders $orgId $wsId

$mp = Invoke-Api POST '/model-providers' -Session $session -ExtraHeaders $h -Body @{
  name = "mock-sp-$suffix"; provider_type = 'mock'; default_model = 'mock-mosaic-1'; is_default = $true
}
Record 'SETUP mock provider' ($mp.Status -in 200,201) "status=$($mp.Status)"

$agt = Invoke-Api POST '/agents' -Session $session -ExtraHeaders $h -Body @{
  name = "sp-agent-$suffix"; instructions = 'do the step'; model_name = "mock-sp-$suffix"
  policies = @{ allowed_tools = @() }
}
$agtId = [string]$agt.Json.data.agent.id
Record 'SETUP agent' ($agtId -like 'agt_*') "status=$($agt.Status) agent=$agtId"

# Helper: create a workflow with given stages
function New-Workflow([string]$name, [array]$stages) {
  $r = Invoke-Api POST '/workflows' -Session $session -ExtraHeaders $h -Body @{ name = $name; stages = $stages }
  return [pscustomobject]@{ Resp = $r; Id = [string]$r.Json.data.template.id }
}
function Submit-Run([string]$wfId, [string]$goal) {
  $r = Invoke-Api POST '/team-missions' -Session $session -ExtraHeaders $h -Body @{
    project_id = $prjId; workflow_template_id = $wfId; goal = $goal; execute_now = $true
  }
  return [pscustomobject]@{ Resp = $r; Id = [string]$r.Json.data.mission_run.id }
}

# ============ TC-01: pause_after=true -> run reaches paused, downstream stays pending ============
$wf1 = New-Workflow "sp-wf-pause-$suffix" @(
  @{ name = 'draft'; required = $true; agent_id = $agtId; pause_after = $true },
  @{ name = 'finish'; required = $true; agent_id = $agtId }
)
$run1 = Submit-Run $wf1.Id 'pause after draft'
$r1 = Wait-Run $session $orgId $run1.Id @('paused','completed','failed') 60
Record 'TC-01 run pauses' ($r1.Status -eq 'paused') "run=$($run1.Id) status=$($r1.Status)"
$detail = $r1.Json.data
$wiFinish = @($detail.work_items | Where-Object { $_.stage_name -eq 'finish' })
Record 'TC-01 pause_work_item_id set' (-not [string]::IsNullOrEmpty([string]$detail.pause_work_item_id)) "pause_wi=$($detail.pause_work_item_id)"
$finishPending = ($wiFinish.Count -eq 0) -or (@($wiFinish | Where-Object { $_.status -ne 'pending' }).Count -eq 0)
Record 'TC-01 downstream stays pending' $finishPending "finish statuses=$(($wiFinish | ForEach-Object { $_.status }) -join ',')"

# ============ TC-02: continue -> run completes ============
$cont = Invoke-Api POST "/mission-runs/$($run1.Id)/continue" -Session $session -ExtraHeaders $h -Body @{}
$r1b = Wait-Run $session $orgId $run1.Id @('completed','failed','cancelled') 60
Record 'TC-02 continue endpoint' ($cont.Status -in 200,201 -and $cont.Json.code -eq 0) "status=$($cont.Status) code=$($cont.Json.code)"
Record 'TC-02 completes after continue' ($r1b.Status -eq 'completed') "status=$($r1b.Status)"

# ============ TC-03: default (no pause_after) -> auto-advance, no pause ============
$wf2 = New-Workflow "sp-wf-auto-$suffix" @(
  @{ name = 'draft'; required = $true; agent_id = $agtId },
  @{ name = 'finish'; required = $true; agent_id = $agtId }
)
$run2 = Submit-Run $wf2.Id 'auto advance'
$r2 = Wait-Run $session $orgId $run2.Id @('completed','failed','paused') 60
Record 'TC-03 default auto-advance (ADR: pause_after default false)' ($r2.Status -eq 'completed') "run=$($run2.Id) status=$($r2.Status)"

# ============ TC-04: followup creates new round, old item stays succeeded ============
$wf3 = New-Workflow "sp-wf-followup-$suffix" @(
  @{ name = 'draft'; required = $true; agent_id = $agtId; pause_after = $true }
)
$run3 = Submit-Run $wf3.Id 'followup test'
$r3 = Wait-Run $session $orgId $run3.Id @('paused','completed','failed') 60
$oldWi = [string]$r3.Json.data.pause_work_item_id
$fu = Invoke-Api POST "/mission-runs/$($run3.Id)/revise" -Session $session -ExtraHeaders $h -Body @{
  action = 'followup'; note = 'please refine the draft'; target_work_item_id = $oldWi
}
$r3b = Wait-Run $session $orgId $run3.Id @('paused','completed','failed') 60
$wi3 = @($r3b.Json.data.work_items)
$round2 = @($wi3 | Where-Object { $_.round -ge 2 -and $_.supersedes_work_item_id -eq $oldWi })
$oldStill = @($wi3 | Where-Object { $_.id -eq $oldWi -and $_.status -eq 'succeeded' })
Record 'TC-04 followup endpoint' ($fu.Status -in 200,201 -and $fu.Json.code -eq 0) "status=$($fu.Status) msg=$($fu.Json.message)"
Record 'TC-04 new round item created' ($round2.Count -ge 1) "round2 items=$($round2.Count)"
Record 'TC-04 old item stays succeeded' ($oldStill.Count -eq 1) "old succeeded rows=$($oldStill.Count)"

# ============ TC-05: redo cap of 3 -> 4th returns conflict (409) ============
$wf4 = New-Workflow "sp-wf-redo-$suffix" @(
  @{ name = 'draft'; required = $true; agent_id = $agtId; pause_after = $true }
)
$run4 = Submit-Run $wf4.Id 'redo cap test'
$redoStatuses = @()
$fourthStatus = $null
$rr = Wait-Run $session $orgId $run4.Id @('paused','completed','failed') 60
$pwi = [string]$rr.Json.data.pause_work_item_id
for ($i = 1; $i -le 4; $i++) {
  if ($rr.Status -ne 'paused' -or [string]::IsNullOrEmpty($pwi)) {
    $redoStatuses += "iter$i=NOT_PAUSED($($rr.Status))"
    break
  }
  $rv = Invoke-Api POST "/mission-runs/$($run4.Id)/revise" -Session $session -ExtraHeaders $h -Body @{
    action = 'redo'; note = "redo pass $i"; target_work_item_id = $pwi
  }
  $redoStatuses += "iter$i=$($rv.Status)/pwi=$($pwi.Substring([Math]::Max(0,$pwi.Length-6)))"
  if ($i -eq 4) {
    $fourthStatus = $rv.Status
    break
  }
  # Wait for the next round's pause point (status paused AND pause_work_item_id changed).
  $prevPwi = $pwi
  $rr = Wait-Run $session $orgId $run4.Id @('paused','completed','failed') 60 $prevPwi
  $pwi = [string]$rr.Json.data.pause_work_item_id
  $wiSummary = @($rr.Json.data.work_items | ForEach-Object { "$($_.node_key):r$($_.round):$($_.status)" }) -join ','
  Write-Output "       [diag iter$i] nextStatus=$($rr.Status) pauseWI=$($pwi.Substring([Math]::Max(0,$pwi.Length-6))) wis=[$wiSummary]"
}
Record 'TC-05 redo cap enforced (409 on 4th)' ($fourthStatus -eq 409) "4th redo status=$fourthStatus; trace=$($redoStatuses -join ' | ')"

# ============ TC-06: revise with empty note -> 422/400 (validation) ============
$emptyNote = Invoke-Api POST "/mission-runs/$($run4.Id)/revise" -Session $session -ExtraHeaders $h -Body @{
  action = 'redo'; note = '   '; target_work_item_id = 'x'
}
Record 'TC-06 empty note rejected' ($emptyNote.Status -ge 400) "status=$($emptyNote.Status)"

# ============ TC-07: cancel a paused run -> run becomes cancelled, no hang ============
$wf5 = New-Workflow "sp-wf-cancel-$suffix" @(
  @{ name = 'draft'; required = $true; agent_id = $agtId; pause_after = $true }
)
$run5 = Submit-Run $wf5.Id 'cancel while paused'
$r5 = Wait-Run $session $orgId $run5.Id @('paused','completed','failed') 60
$cx = Invoke-Api POST "/mission-runs/$($run5.Id)/cancel" -Session $session -ExtraHeaders $h -Body @{ reason = 'test cancel' }
$r5b = Invoke-Api GET "/mission-runs/$($run5.Id)" -Session $session -ExtraHeaders $h
Record 'TC-07 cancel endpoint (paused)' ($cx.Status -in 200,201) "status=$($cx.Status)"
Record 'TC-07 run is cancelled' ([string]$r5b.Json.data.mission_run.status -eq 'cancelled') "status=$($r5b.Json.data.mission_run.status)"

# ============ SUMMARY ============
$pass = @($results | Where-Object { $_.Pass }).Count
$fail = @($results | Where-Object { -not $_.Pass }).Count
Write-Output "=== SUMMARY: PASS=$pass FAIL=$fail TOTAL=$($results.Count) ==="
