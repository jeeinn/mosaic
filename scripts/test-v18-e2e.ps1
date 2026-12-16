# Live E2E — V1.8 branch (document versions / context picker / user timezone)
# Against local Mosaic at :8000. Produces structured PASS/FAIL lines for the test report.
$ErrorActionPreference = 'Continue'
$env:NO_PROXY = '*'; $env:no_proxy = '*'
$env:HTTP_PROXY = ''; $env:HTTPS_PROXY = ''; $env:http_proxy = ''; $env:https_proxy = ''
$base = 'http://127.0.0.1:8000/api/v1'
$webBase = 'http://127.0.0.1:8000'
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

function Get-Page {
  param([string]$Path, $Session)
  try {
    $resp = Invoke-WebRequest -Uri "$webBase$Path" -WebSession $Session -UseBasicParsing -Headers @{}
    return [pscustomobject]@{ Status = [int]$resp.StatusCode; Raw = $resp.Content }
  } catch {
    $status = 0
    if ($_.Exception.Response) { try { $status = [int]$_.Exception.Response.StatusCode } catch {} }
    return [pscustomobject]@{ Status = $status; Raw = '' }
  }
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

function Sha256Hex([string]$text) {
  $bytes = [System.Text.Encoding]::UTF8.GetBytes($text)
  $hash = [System.Security.Cryptography.SHA256]::HashData($bytes)
  return ([System.BitConverter]::ToString($hash) -replace '-', '').ToLowerInvariant()
}

function Wait-Run($Session, $OrgId, $RunId, [string[]]$Targets, [int]$TimeoutSec = 60) {
  $deadline = (Get-Date).AddSeconds($TimeoutSec)
  while ((Get-Date) -lt $deadline) {
    $st = Invoke-Api GET "/mission-runs/$RunId" -Session $Session -ExtraHeaders (OrgHeaders $OrgId)
    if ($st.Json.code -eq 0) {
      $status = [string]$st.Json.data.mission_run.status
      if ($status -in $Targets) {
        return [pscustomobject]@{ Status = $status; Json = $st.Json; Raw = $st.Raw }
      }
    }
    Start-Sleep -Milliseconds 400
  }
  return [pscustomobject]@{ Status = 'TIMEOUT'; Json = $null; Raw = '' }
}

$suffix = [guid]::NewGuid().ToString('N').Substring(0, 8)
$email = "v18_$suffix@mosaic.local"
$session = New-Object Microsoft.PowerShell.Commands.WebRequestSession
Write-Output "=== V1.8 E2E suffix=$suffix email=$email ==="

# --- Setup: register + mock provider + agent ---
$reg = Invoke-Api POST '/auth/register' -Session $session -Body @{ name = "V18 $suffix"; email = $email; password = 'password123' }
$orgId = [string]$reg.Json.data.bootstrap.default_organization_id
$wsId = [string]$reg.Json.data.bootstrap.default_workspace_id
$prjId = [string]$reg.Json.data.bootstrap.default_project_id
$userId = [string]$reg.Json.data.user.id
Record 'SETUP register' ($reg.Status -in 200,201 -and $orgId -like 'org_*') "status=$($reg.Status) org=$orgId prj=$prjId user=$userId"
$h = OrgHeaders $orgId $wsId

$mp = Invoke-Api POST '/model-providers' -Session $session -ExtraHeaders $h -Body @{
  name = "mock-v18-$suffix"; provider_type = 'mock'; default_model = 'mock-mosaic-1'; is_default = $true
}
Record 'SETUP mock provider' ($mp.Status -in 200,201) "status=$($mp.Status)"

$agt = Invoke-Api POST '/agents' -Session $session -ExtraHeaders $h -Body @{
  name = "v18-agent-$suffix"; instructions = 'do the step'; model_name = "mock-v18-$suffix"
  policies = @{ allowed_tools = @() }
}
$agtId = [string]$agt.Json.data.agent.id
Record 'SETUP agent' ($agtId -like 'agt_*') "status=$($agt.Status) agent=$agtId"

$wfResp = Invoke-Api POST '/workflows' -Session $session -ExtraHeaders $h -Body @{
  name = "v18-wf-$suffix"; description = 'one research stage'
  stages = @(@{ name = '调研'; required = $true; stage_role = 'research'; agent_id = $agtId })
}
$wfId = [string]$wfResp.Json.data.template.id
Record 'SETUP workflow' ($wfId -like 'wft_*' -or $wfId.Length -gt 3) "status=$($wfResp.Status) wf=$wfId"

# ============================================================
# T1 — Document versions & archive
# ============================================================
$v1Content = "v18 original body $suffix"
$docCreate = Invoke-Api POST '/documents' -Session $session -ExtraHeaders $h -Body @{
  project_id = $prjId; title = "V18Doc-$suffix"; content = $v1Content
}
$docId = [string]$docCreate.Json.data.id
Record 'TC-01 create document' ($docCreate.Status -eq 201 -and $docId -like 'doc_*') "status=$($docCreate.Status) doc=$docId"

$vers1 = Invoke-Api GET "/documents/$docId/versions" -Session $session -ExtraHeaders $h
$vItems = @($vers1.Json.data.items)
$v1 = $vItems | Where-Object { $_.version_number -eq 1 } | Select-Object -First 1
Record 'TC-01 create writes version 1' ($vers1.Status -eq 200 -and $vItems.Count -eq 1 -and $v1.version_number -eq 1 -and $v1.content -eq $v1Content) "status=$($vers1.Status) count=$($vItems.Count) v=$($v1.version_number)"
Record 'TC-01 version id prefix dvr_' ($v1.id -like 'dvr_*') "id=$($v1.id)"
Record 'TC-01 content_sha256 matches' ($v1.content_sha256 -eq (Sha256Hex $v1Content)) "sha=$($v1.content_sha256)"
Record 'TC-01 created_by_user_id = actor' ($v1.created_by_user_id -eq $userId) "created_by=$($v1.created_by_user_id)"
Record 'TC-01 created_at stored UTC (Z)' ($vers1.Raw -match '"created_at":"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?Z"') "rawTime=$([regex]::Match($vers1.Raw, '\"created_at\":\"[^\"]+\"').Value)"

$v2Content = "v18 second body $suffix"
$docPatch = Invoke-Api PATCH "/documents/$docId" -Session $session -ExtraHeaders $h -Body @{
  title = "V18Doc-$suffix-v2"; content = $v2Content
}
$vers2 = Invoke-Api GET "/documents/$docId/versions" -Session $session -ExtraHeaders $h
$v2Items = @($vers2.Json.data.items)
$latest = $v2Items | Where-Object { $_.version_number -eq 2 } | Select-Object -First 1
$first = $v2Items | Where-Object { $_.version_number -eq 1 } | Select-Object -First 1
Record 'TC-02 patch document ok' ($docPatch.Status -eq 200) "status=$($docPatch.Status)"
Record 'TC-02 patch appends version 2' ($v2Items.Count -eq 2 -and $latest.version_number -eq 2 -and $latest.content -eq $v2Content -and $latest.title -eq "V18Doc-$suffix-v2") "count=$($v2Items.Count) latest=$($latest.version_number)"
Record 'TC-02 versions listed newest first' ($v2Items[0].version_number -eq 2 -and $v2Items[1].version_number -eq 1) "order=$(($v2Items | ForEach-Object { $_.version_number }) -join ',')"
Record 'TC-02 v1 snapshot unchanged' ($first.content -eq $v1Content -and $first.content_sha256 -eq (Sha256Hex $v1Content)) "v1_sha=$($first.content_sha256)"
Record 'TC-02 v2 sha differs & matches' ($latest.content_sha256 -eq (Sha256Hex $v2Content) -and $latest.content_sha256 -ne $first.content_sha256) "v2_sha=$($latest.content_sha256)"

$getV1 = Invoke-Api GET "/documents/$docId/versions/1" -Session $session -ExtraHeaders $h
$getV0 = Invoke-Api GET "/documents/$docId/versions/0" -Session $session -ExtraHeaders $h
$getV99 = Invoke-Api GET "/documents/$docId/versions/99" -Session $session -ExtraHeaders $h
$getVabc = Invoke-Api GET "/documents/$docId/versions/abc" -Session $session -ExtraHeaders $h
Record 'TC-03 GET version 1 replays content' ($getV1.Status -eq 200 -and $getV1.Json.data.content -eq $v1Content -and $getV1.Json.data.version_number -eq 1) "status=$($getV1.Status)"
Record 'TC-03 version 0 -> 400' ($getV0.Status -eq 400) "status=$($getV0.Status) code=$($getV0.Json.code)"
Record 'TC-03 version 99 -> 404' ($getV99.Status -eq 404) "status=$($getV99.Status) code=$($getV99.Json.code)"
Record 'TC-03 version abc -> 400' ($getVabc.Status -eq 400) "status=$($getVabc.Status) code=$($getVabc.Json.code)"

$searchBefore = Invoke-Api GET "/documents?project_id=$prjId&q=$suffix" -Session $session -ExtraHeaders $h
Record 'TC-04 active doc found by search' (@($searchBefore.Json.data.items | Where-Object { $_.id -eq $docId }).Count -eq 1) "count=$(@($searchBefore.Json.data.items).Count)"

# Archive (DELETE)
$del = Invoke-Api DELETE "/documents/$docId" -Session $session -ExtraHeaders $h
$searchAfter = Invoke-Api GET "/documents?project_id=$prjId&q=$suffix" -Session $session -ExtraHeaders $h
$patchArchived = Invoke-Api PATCH "/documents/$docId" -Session $session -ExtraHeaders $h -Body @{ title = 'x'; content = 'y' }
$delAgain = Invoke-Api DELETE "/documents/$docId" -Session $session -ExtraHeaders $h
$versArchived = Invoke-Api GET "/documents/$docId/versions" -Session $session -ExtraHeaders $h
$getV1Archived = Invoke-Api GET "/documents/$docId/versions/1" -Session $session -ExtraHeaders $h
Record 'TC-05 DELETE archives document (200)' ($del.Status -eq 200) "status=$($del.Status)"
Record 'TC-05 archived hidden from search' (@($searchAfter.Json.data.items | Where-Object { $_.id -eq $docId }).Count -eq 0) "count=$(@($searchAfter.Json.data.items).Count)"
$searchWithArchived = Invoke-Api GET "/documents?project_id=$prjId&q=$suffix&include_archived=1" -Session $session -ExtraHeaders $h
$archivedRow = $searchWithArchived.Json.data.items | Where-Object { $_.id -eq $docId } | Select-Object -First 1
Record 'TC-05 include_archived=1 lists archived with archived_at' ($searchWithArchived.Status -eq 200 -and $archivedRow -and [string]$archivedRow.archived_at -ne '') "status=$($searchWithArchived.Status) found=$([bool]$archivedRow)"
Record 'TC-05 archived PATCH -> 404' ($patchArchived.Status -eq 404) "status=$($patchArchived.Status)"
Record 'TC-05 archived DELETE again -> 404' ($delAgain.Status -eq 404) "status=$($delAgain.Status)"
Record 'TC-05 archived versions still readable' ($versArchived.Status -eq 200 -and @($versArchived.Json.data.items).Count -eq 2 -and $getV1Archived.Status -eq 200 -and $getV1Archived.Json.data.content -eq $v1Content) "status=$($versArchived.Status) count=$(@($versArchived.Json.data.items).Count)"

# Archived document cannot be new context ref
$ctxArchived = Invoke-Api POST '/team-missions' -Session $session -ExtraHeaders $h -Body @{
  project_id = $prjId; workflow_template_id = $wfId; goal = 'archived ref'; execute_now = $false
  context_refs = @(@{ source_type = 'document'; source_id = $docId })
}
Record 'TC-06 archived doc as context_ref -> 404' ($ctxArchived.Status -eq 404) "status=$($ctxArchived.Status) code=$($ctxArchived.Json.code)"

# ============================================================
# T1/T2 — live document + artifact for context & frozen manifest
# ============================================================
$liveContent = "v18 live context body $suffix"
$liveDocResp = Invoke-Api POST '/documents' -Session $session -ExtraHeaders $h -Body @{
  project_id = $prjId; title = "V18Live-$suffix"; content = $liveContent
}
$liveDocId = [string]$liveDocResp.Json.data.id

$topic = "V18ArtAlpha $suffix"
$research = Invoke-Api POST '/research/missions' -Session $session -ExtraHeaders $h -Body @{ topic = $topic }
$researchRunId = [string]$research.Json.data.mission_run.id
Record 'SETUP research mission accepted' ($research.Status -eq 202 -and $researchRunId -like 'run_*') "status=$($research.Status) run=$researchRunId msg=$($research.Json.message)"
$rr = Wait-Run $session $orgId $researchRunId @('completed','failed','cancelled') 90
$artItems = @($rr.Json.data.artifacts)
$artId = ''
if ($artItems.Count -gt 0) { $artId = [string]$artItems[0].id }
Record 'SETUP research produced artifact' ($rr.Status -eq 'completed' -and $artId -like 'art_*') "status=$($rr.Status) artifacts=$($artItems.Count) art=$artId"

# Frozen manifest: submit team mission referencing live doc, then modify/archive doc
$ctxSubmit = Invoke-Api POST '/team-missions' -Session $session -ExtraHeaders $h -Body @{
  project_id = $prjId; workflow_template_id = $wfId; goal = 'frozen manifest check'; execute_now = $true
  context_refs = @(@{ source_type = 'document'; source_id = $liveDocId })
}
$runId = [string]$ctxSubmit.Json.data.mission_run.id
Record 'TC-07 mission with document context accepted' ($ctxSubmit.Status -eq 202 -and $runId -like 'run_*') "status=$($ctxSubmit.Status) run=$runId"
$runDone = Wait-Run $session $orgId $runId @('completed','failed','cancelled') 90
$beforeDetail = Invoke-Api GET "/mission-runs/$runId" -Session $session -ExtraHeaders $h
$beforeHash = [string]$beforeDetail.Json.data.context.manifest_hash
Record 'TC-07 frozen manifest carries document body' ($runDone.Status -eq 'completed' -and $beforeDetail.Raw.Contains($liveContent) -and $beforeHash.Length -eq 64) "status=$($runDone.Status) hash=$($beforeHash)"

$livePatch = Invoke-Api PATCH "/documents/$liveDocId" -Session $session -ExtraHeaders $h -Body @{ title = "V18Live-$suffix-v2"; content = "changed body $suffix" }
$liveArchive = Invoke-Api DELETE "/documents/$liveDocId" -Session $session -ExtraHeaders $h
$afterDetail = Invoke-Api GET "/mission-runs/$runId" -Session $session -ExtraHeaders $h
$afterHash = [string]$afterDetail.Json.data.context.manifest_hash
Record 'TC-07 manifest hash unchanged after edit+archive' ($livePatch.Status -eq 200 -and $liveArchive.Status -eq 200 -and $afterHash -eq $beforeHash -and $afterDetail.Raw.Contains($liveContent)) "before=$beforeHash after=$afterHash"

# ============================================================
# T2 — Context picker search / filters / cross-tenant
# ============================================================
# Active doc for search and context protocol
$pickerAlpha = Invoke-Api POST '/documents' -Session $session -ExtraHeaders $h -Body @{
  project_id = $prjId; title = "PickerAlpha-$suffix"; content = "alpha picker body"
}
$pickerBeta = Invoke-Api POST '/documents' -Session $session -ExtraHeaders $h -Body @{
  project_id = $prjId; title = "PickerBeta-$suffix"; content = "beta picker body"
}
$alphaId = [string]$pickerAlpha.Json.data.id
$betaId = [string]$pickerBeta.Json.data.id
# No DELETE anymore (archive). Need a hidden item: create doc then archive.
$hiddenDoc = Invoke-Api POST '/documents' -Session $session -ExtraHeaders $h -Body @{
  project_id = $prjId; title = "PickerAlphaArchived-$suffix"; content = "alpha archived body"
}
$hiddenId = [string]$hiddenDoc.Json.data.id
$null = Invoke-Api DELETE "/documents/$hiddenId" -Session $session -ExtraHeaders $h

$docsQ = Invoke-Api GET "/documents?project_id=$prjId&q=PickerAlpha" -Session $session -ExtraHeaders $h
$docIds = @($docsQ.Json.data.items | ForEach-Object { $_.id })
Record 'TC-08 doc search matches title, excludes archived' ($docsQ.Status -eq 200 -and $docIds -contains $alphaId -and $docIds -notcontains $betaId -and $docIds -notcontains $hiddenId) "ids=$($docIds -join ',')"
$docsQArchived = Invoke-Api GET "/documents?project_id=$prjId&q=PickerAlpha&include_archived=1" -Session $session -ExtraHeaders $h
$archIds = @($docsQArchived.Json.data.items | ForEach-Object { $_.id })
Record 'TC-08 include_archived=1 includes archived, q still filters' ($docsQArchived.Status -eq 200 -and $archIds -contains $alphaId -and $archIds -contains $hiddenId -and $archIds -notcontains $betaId) "ids=$($archIds -join ',')"
$docsQEmpty = Invoke-Api GET "/documents?project_id=$prjId&q=NoSuchKeyword$suffix" -Session $session -ExtraHeaders $h
Record 'TC-08 doc search no-match empty' ($docsQEmpty.Status -eq 200 -and @($docsQEmpty.Json.data.items).Count -eq 0) "count=$(@($docsQEmpty.Json.data.items).Count)"

if ($artId) {
  $artsByMission = Invoke-Api GET "/artifacts?project_id=$prjId&limit=50&q=V18ArtAlpha" -Session $session -ExtraHeaders $h
  $artIdsM = @($artsByMission.Json.data.items | ForEach-Object { $_.id })
  $artsByName = Invoke-Api GET "/artifacts?project_id=$prjId&limit=50&q=report" -Session $session -ExtraHeaders $h
  $artIdsN = @($artsByName.Json.data.items | ForEach-Object { $_.id })
  $artsEmpty = Invoke-Api GET "/artifacts?project_id=$prjId&limit=50&q=NoSuchArt$suffix" -Session $session -ExtraHeaders $h
  Record 'TC-10 artifact search by mission title' ($artsByMission.Status -eq 200 -and $artIdsM -contains $artId) "ids=$($artIdsM -join ',')"
  Record 'TC-10 artifact search by artifact name' ($artsByName.Status -eq 200 -and $artIdsN -contains $artId) "ids=$($artIdsN -join ',')"
  Record 'TC-10 artifact search no-match empty' ($artsEmpty.Status -eq 200 -and @($artsEmpty.Json.data.items).Count -eq 0) "count=$(@($artsEmpty.Json.data.items).Count)"
} else {
  Record 'TC-10 artifact search' $false 'no artifact available from research run'
}

# context_refs protocol unchanged: doc + artifact both attached
if ($artId) {
  $both = Invoke-Api POST '/team-missions' -Session $session -ExtraHeaders $h -Body @{
    project_id = $prjId; workflow_template_id = $wfId; goal = 'context protocol check'; execute_now = $false
    context_refs = @(
      @{ source_type = 'document'; source_id = $alphaId },
      @{ source_type = 'artifact'; source_id = $artId }
    )
  }
  $bothMissionId = [string]$both.Json.data.mission.id
  $bothDetail = Invoke-Api GET "/missions/$bothMissionId/context" -Session $session -ExtraHeaders $h
  $refs = @($bothDetail.Json.data.refs)
  $refTypes = @($refs | ForEach-Object { $_.source_type })
  Record 'TC-11 context_refs doc+artifact accepted' ($both.Status -eq 201 -and $refs.Count -eq 2 -and ($refTypes -contains 'document') -and ($refTypes -contains 'artifact')) "status=$($both.Status) refs=$($refs.Count) types=$($refTypes -join ',')"
} else {
  Record 'TC-11 context_refs doc+artifact accepted' $false 'no artifact available'
}

# Save artifact as document starts at version 1
if ($artId) {
  $saved = Invoke-Api POST "/artifacts/$artId/save-as-document" -Session $session -ExtraHeaders $h -Body @{}
  $savedDocId = [string]$saved.Json.data.id
  $savedVers = Invoke-Api GET "/documents/$savedDocId/versions" -Session $session -ExtraHeaders $h
  $savedItems = @($savedVers.Json.data.items)
  Record 'TC-12 save artifact as document -> version 1' ($saved.Status -eq 201 -and $savedItems.Count -eq 1 -and $savedItems[0].version_number -eq 1 -and $savedItems[0].content.Length -gt 0) "status=$($saved.Status) count=$($savedItems.Count)"
} else {
  Record 'TC-12 save artifact as document -> version 1' $false 'no artifact available'
}

# Cross-tenant: user B cannot read A's docs/artifacts/versions
$sessionB = New-Object Microsoft.PowerShell.Commands.WebRequestSession
$suffixB = [guid]::NewGuid().ToString('N').Substring(0, 8)
$regB = Invoke-Api POST '/auth/register' -Session $sessionB -Body @{ name = "V18B $suffixB"; email = "v18b_$suffixB@mosaic.local"; password = 'password123' }
$orgB = [string]$regB.Json.data.bootstrap.default_organization_id
$hB = OrgHeaders $orgB
$foreignDocs = Invoke-Api GET "/documents?project_id=$prjId&q=PickerAlpha" -Session $sessionB -ExtraHeaders $hB
$foreignDocsArchived = Invoke-Api GET "/documents?project_id=$prjId&q=PickerAlpha&include_archived=1" -Session $sessionB -ExtraHeaders $hB
$foreignArts = Invoke-Api GET "/artifacts?project_id=$prjId&q=V18ArtAlpha" -Session $sessionB -ExtraHeaders $hB
$foreignVers = Invoke-Api GET "/documents/$alphaId/versions" -Session $sessionB -ExtraHeaders $hB
$foreignVer1 = Invoke-Api GET "/documents/$alphaId/versions/1" -Session $sessionB -ExtraHeaders $hB
Record 'TC-13 cross-tenant doc search does not leak' ($foreignDocs.Status -eq 200 -and $foreignDocs.Raw -notmatch [regex]::Escape($alphaId)) "status=$($foreignDocs.Status)"
Record 'TC-13 cross-tenant include_archived does not leak' ($foreignDocsArchived.Status -eq 200 -and $foreignDocsArchived.Raw -notmatch [regex]::Escape($hiddenId) -and $foreignDocsArchived.Raw -notmatch [regex]::Escape($alphaId)) "status=$($foreignDocsArchived.Status)"
Record 'TC-13 cross-tenant artifact search does not leak' ($foreignArts.Status -eq 200 -and $foreignArts.Raw -notmatch [regex]::Escape($artId)) "status=$($foreignArts.Status)"
Record 'TC-13 cross-tenant versions -> 404' ($foreignVers.Status -eq 404 -and $foreignVer1.Status -eq 404) "list=$($foreignVers.Status) detail=$($foreignVer1.Status)"

# ============================================================
# T3 — User timezone preference
# ============================================================
$guest = New-Object Microsoft.PowerShell.Commands.WebRequestSession
$guestGet = Invoke-Api GET '/auth/me/preferences' -Session $guest
$guestPatch = Invoke-Api PATCH '/auth/me/preferences' -Session $guest -Body @{ timezone = 'Asia/Shanghai' }
Record 'TC-14 guest preferences -> 401' ($guestGet.Status -eq 401 -and $guestPatch.Status -eq 401) "get=$($guestGet.Status) patch=$($guestPatch.Status)"

$meReg = Invoke-Api GET '/auth/me' -Session $session -ExtraHeaders $h
$prefs0 = Invoke-Api GET '/auth/me/preferences' -Session $session -ExtraHeaders $h
Record 'TC-15 register defaults locale/timezone' ($reg.Json.data.user.locale -eq 'zh-CN' -and $reg.Json.data.user.timezone -eq 'UTC' -and $reg.Json.data.user.appearance -eq 'auto' -and $meReg.Json.data.timezone -eq 'UTC' -and $meReg.Json.data.appearance -eq 'auto' -and $prefs0.Json.data.locale -eq 'zh-CN' -and $prefs0.Json.data.timezone -eq 'UTC' -and $prefs0.Json.data.appearance -eq 'auto') "locale=$($reg.Json.data.user.locale) tz=$($reg.Json.data.user.timezone) appearance=$($reg.Json.data.user.appearance) me_tz=$($meReg.Json.data.timezone)"

$p1 = Invoke-Api PATCH '/auth/me/preferences' -Session $session -ExtraHeaders $h -Body @{ timezone = 'Asia/Shanghai' }
Record 'TC-16 PATCH timezone keeps locale' ($p1.Status -eq 200 -and $p1.Json.data.timezone -eq 'Asia/Shanghai' -and $p1.Json.data.locale -eq 'zh-CN' -and $p1.Json.data.appearance -eq 'auto') "status=$($p1.Status) tz=$($p1.Json.data.timezone) locale=$($p1.Json.data.locale)"
$p2 = Invoke-Api PATCH '/auth/me/preferences' -Session $session -ExtraHeaders $h -Body @{ locale = 'en-US' }
Record 'TC-16 PATCH locale keeps timezone' ($p2.Status -eq 200 -and $p2.Json.data.locale -eq 'en-US' -and $p2.Json.data.timezone -eq 'Asia/Shanghai' -and $p2.Json.data.appearance -eq 'auto') "status=$($p2.Status) tz=$($p2.Json.data.timezone) locale=$($p2.Json.data.locale)"
$p3 = Invoke-Api PATCH '/auth/me/preferences' -Session $session -ExtraHeaders $h -Body @{ appearance = 'dark' }
Record 'TC-16 PATCH appearance keeps locale/timezone' ($p3.Status -eq 200 -and $p3.Json.data.appearance -eq 'dark' -and $p3.Json.data.locale -eq 'en-US' -and $p3.Json.data.timezone -eq 'Asia/Shanghai') "status=$($p3.Status) appearance=$($p3.Json.data.appearance) tz=$($p3.Json.data.timezone)"

$emptyBody = Invoke-Api PATCH '/auth/me/preferences' -Session $session -ExtraHeaders $h -Body @{}
Record 'TC-17 empty body -> 400' ($emptyBody.Status -eq 400) "status=$($emptyBody.Status) code=$($emptyBody.Json.code)"
$badAll = $true; $badTrace = @()
foreach ($bad in @('Mars/Olympus', 'Local', 'asia/shanghai', 'Asia/Shangai')) {
  $r = Invoke-Api PATCH '/auth/me/preferences' -Session $session -ExtraHeaders $h -Body @{ timezone = $bad }
  $badTrace += "$bad=$($r.Status)/$($r.Json.code)"
  if ($r.Status -ne 400 -or $r.Json.code -ne 20001) { $badAll = $false }
}
Record 'TC-17 invalid timezones -> 400 code 20001' $badAll ($badTrace -join ' ')
$badAppearAll = $true; $badAppearTrace = @()
foreach ($bad in @('sepia', 'system-dark')) {
  $r = Invoke-Api PATCH '/auth/me/preferences' -Session $session -ExtraHeaders $h -Body @{ appearance = $bad }
  $badAppearTrace += "$bad=$($r.Status)/$($r.Json.code)"
  if ($r.Status -ne 400 -or $r.Json.code -ne 20001) { $badAppearAll = $false }
}
Record 'TC-17 invalid appearance -> 400 code 20001' $badAppearAll ($badAppearTrace -join ' ')
$badLocale = Invoke-Api PATCH '/auth/me/preferences' -Session $session -ExtraHeaders $h -Body @{ locale = 'en-us' }
Record 'TC-17 invalid locale en-us -> 400' ($badLocale.Status -eq 400) "status=$($badLocale.Status) code=$($badLocale.Json.code)"

$blankTz = Invoke-Api PATCH '/auth/me/preferences' -Session $session -ExtraHeaders $h -Body @{ timezone = '   ' }
Record 'TC-18 blank timezone resets UTC' ($blankTz.Status -eq 200 -and $blankTz.Json.data.timezone -eq 'UTC' -and $blankTz.Json.data.appearance -eq 'dark') "status=$($blankTz.Status) tz=$($blankTz.Json.data.timezone)"
$blankLocale = Invoke-Api PATCH '/auth/me/preferences' -Session $session -ExtraHeaders $h -Body @{ locale = '' }
Record 'TC-18 blank locale resets zh-CN' ($blankLocale.Status -eq 200 -and $blankLocale.Json.data.locale -eq 'zh-CN') "status=$($blankLocale.Status) locale=$($blankLocale.Json.data.locale)"
$blankAppear = Invoke-Api PATCH '/auth/me/preferences' -Session $session -ExtraHeaders $h -Body @{ appearance = '   ' }
Record 'TC-18 blank appearance resets auto' ($blankAppear.Status -eq 200 -and $blankAppear.Json.data.appearance -eq 'auto') "status=$($blankAppear.Status) appearance=$($blankAppear.Json.data.appearance)"
$null = Invoke-Api PATCH '/auth/me/preferences' -Session $session -ExtraHeaders $h -Body @{ timezone = 'Asia/Shanghai'; locale = 'en-US'; appearance = 'dark' }

# Inertia shared prop reflects timezone/appearance (server-rendered data-page)
$settingsPage = Get-Page '/settings' $session
$pageOk = ($settingsPage.Status -eq 200 -and $settingsPage.Raw.Contains('Asia/Shanghai') -and $settingsPage.Raw.Contains('en-US') -and $settingsPage.Raw.Contains('dark'))
Record 'TC-19 Inertia shared page prop carries timezone/appearance' $pageOk "status=$($settingsPage.Status) hasTz=$($settingsPage.Raw.Contains('Asia/Shanghai'))"
$prefsPage = Get-Page '/preferences' $session
$prefsOk = ($prefsPage.Status -eq 200 -and $prefsPage.Raw.Contains('Preferences/Index') -and $prefsPage.Raw.Contains('var serverMode = "dark"'))
Record 'TC-19 /preferences renders Appearance/Index with first-paint appearance' $prefsOk "status=$($prefsPage.Status) boot=$($prefsPage.Raw.Contains('var serverMode = "dark"'))"

# Persist across logout/login
$null = Invoke-Api POST '/auth/logout' -Session $session -Body @{}
$login = Invoke-Api POST '/auth/login' -Session $session -Body @{ email = $email; password = 'password123' }
$afterLogin = Invoke-Api GET '/auth/me/preferences' -Session $session -ExtraHeaders $h
Record 'TC-20 persists across logout/login' ($login.Status -eq 200 -and $afterLogin.Json.data.locale -eq 'en-US' -and $afterLogin.Json.data.timezone -eq 'Asia/Shanghai' -and $afterLogin.Json.data.appearance -eq 'dark') "login=$($login.Status) locale=$($afterLogin.Json.data.locale) tz=$($afterLogin.Json.data.timezone) appearance=$($afterLogin.Json.data.appearance)"

# Second user default isolated
$bPrefs = Invoke-Api GET '/auth/me/preferences' -Session $sessionB -ExtraHeaders $hB
Record 'TC-21 other user has default timezone/appearance' ($bPrefs.Json.data.timezone -eq 'UTC' -and $bPrefs.Json.data.locale -eq 'zh-CN' -and $bPrefs.Json.data.appearance -eq 'auto') "tz=$($bPrefs.Json.data.timezone) locale=$($bPrefs.Json.data.locale) appearance=$($bPrefs.Json.data.appearance)"
$bPatch = Invoke-Api PATCH '/auth/me/preferences' -Session $sessionB -ExtraHeaders $hB -Body @{ timezone = 'Europe/London'; user_id = $userId }
$aPrefs = Invoke-Api GET '/auth/me/preferences' -Session $session -ExtraHeaders $h
Record 'TC-21 forged user_id does not alter actor A' ($bPatch.Status -eq 200 -and $bPatch.Json.data.timezone -eq 'Europe/London' -and $aPrefs.Json.data.timezone -eq 'Asia/Shanghai') "b_tz=$($bPatch.Json.data.timezone) a_tz=$($aPrefs.Json.data.timezone)"

# ============================================================
# SUMMARY
# ============================================================
$pass = @($results | Where-Object { $_.Pass }).Count
$fail = @($results | Where-Object { -not $_.Pass }).Count
Write-Output "=== SUMMARY: PASS=$pass FAIL=$fail TOTAL=$($results.Count) ==="