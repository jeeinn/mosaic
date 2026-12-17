# Mosaic E2E shared module (single place for API helpers, server lifecycle,
# deterministic verify gate and real-LLM/Gitea smoke suites).
# Suites: Prep, Flows, Custom, Retry, Deterministic.
# Entry point: scripts/e2e/Run-E2E.ps1

Set-StrictMode -Off

function Set-E2ENoProxy {
  $env:NO_PROXY = '*'; $env:no_proxy = '*'
  $env:HTTP_PROXY = ''; $env:http_proxy = ''
  $env:HTTPS_PROXY = ''; $env:https_proxy = ''
}

function Initialize-E2E {
  param([string]$Root)
  Set-E2ENoProxy
  $script:Root = $Root
  $script:Base = 'http://127.0.0.1:8000/api/v1'
  $script:Gitea = 'http://127.0.0.1:13000'
  $script:StatePath = Join-Path $Root 'storage\.e2e-real-state.json'
  $script:GiteaTokenPath = Join-Path $Root 'storage\.gitea-e2e-token'
  $script:GiteaToken = if (Test-Path $script:GiteaTokenPath) { (Get-Content $script:GiteaTokenPath -Raw).Trim() } else { '' }
  $script:State = $null
  if (Test-Path $script:StatePath) { $script:State = Get-Content $script:StatePath -Raw | ConvertFrom-Json }
  $script:Owner = if ($script:State -and $script:State.PSObject.Properties['gitea_owner'] -and $script:State.gitea_owner) { $script:State.gitea_owner } else { 'matea' }
  $script:Repo = if ($script:State -and $script:State.PSObject.Properties['gitea_repo'] -and $script:State.gitea_repo) { $script:State.gitea_repo } else { 'mosaic-intro-html' }
  $script:SshUrl = "ssh://git@127.0.0.1:12222/$($script:Owner)/$($script:Repo).git"
  $script:Results = New-Object System.Collections.ArrayList
  $script:LastErr = ''
  $script:Session = $null
  $script:DevServerPid = $null
  $script:DevServerStartedByUs = $false
}

function Invoke-Api {
  param([string]$Method, [string]$Path, [hashtable]$Body = $null, $Session, [hashtable]$ExtraHeaders = @{})
  $params = @{ Uri = "$($script:Base)$Path"; Method = $Method; WebSession = $Session; Headers = $ExtraHeaders; UseBasicParsing = $true }
  if ($PSVersionTable.PSVersion.Major -ge 7) { $params.SkipHttpErrorCheck = $true }
  if ($null -ne $Body) { $params.ContentType = 'application/json'; $params.Body = ($Body | ConvertTo-Json -Depth 12 -Compress) }
  try { $resp = Invoke-WebRequest @params }
  catch {
    $status = 0; $raw = ''
    if ($_.ErrorDetails -and $_.ErrorDetails.Message) { $raw = $_.ErrorDetails.Message }
    if ($_.Exception.Response) { try { $status = [int]$_.Exception.Response.StatusCode } catch {} }
    if (-not $raw) { $raw = [string]$_.Exception.Message }
    $json = $null; try { $json = $raw | ConvertFrom-Json } catch {}
    return [pscustomobject]@{ Status = $status; Json = $json; Raw = $raw }
  }
  $json = $null; try { $json = $resp.Content | ConvertFrom-Json } catch {}
  return [pscustomobject]@{ Status = [int]$resp.StatusCode; Json = $json; Raw = $resp.Content }
}

function OrgHeaders {
  if (-not $script:State) { return @{} }
  return @{ 'X-Organization-ID' = $script:State.org_id; 'X-Workspace-ID' = $script:State.ws_id }
}

function Record-Result {
  param([string]$Id, [bool]$Pass, [string]$Detail)
  [void]$script:Results.Add([pscustomobject]@{ id = $Id; pass = $Pass; detail = $Detail; at = (Get-Date).ToUniversalTime().ToString('o') })
  $tag = if ($Pass) { 'PASS' } else { 'FAIL' }
  Write-Output "[$tag] $Id :: $Detail"
}

function Login-E2E {
  if (-not $script:State) { throw "missing $($script:StatePath); run -Suite prep first" }
  $script:Session = New-Object Microsoft.PowerShell.Commands.WebRequestSession
  $login = Invoke-Api POST '/auth/login' -Session $script:Session -Body @{ email = $script:State.email; password = $script:State.password }
  if ($login.Json.code -ne 0) { throw "login failed: $($login.Raw)" }
}

function Wait-Run {
  param([string]$RunId, [string[]]$Targets, [int]$TimeoutSec = 180, [string]$ChangedPwiFrom = '')
  $deadline = (Get-Date).AddSeconds($TimeoutSec)
  $last = ''
  while ((Get-Date) -lt $deadline) {
    $res = Invoke-Api GET "/mission-runs/$RunId" -Session $script:Session -ExtraHeaders (OrgHeaders)
    if ($res.Json.code -eq 0) {
      $status = [string]$res.Json.data.mission_run.status
      $last = $status
      if ($status -in $Targets) {
        if ([string]::IsNullOrEmpty($ChangedPwiFrom) -or $status -ne 'paused') { return $res }
        $cur = [string]$res.Json.data.pause_work_item_id
        if (-not [string]::IsNullOrEmpty($cur) -and $cur -ne $ChangedPwiFrom) { return $res }
      }
      if ($status -in @('failed', 'cancelled') -and $status -notin $Targets) { return $res }
    }
    Start-Sleep -Milliseconds 700
  }
  return [pscustomobject]@{ Status = 0; Json = $null; Raw = "TIMEOUT last=$last" }
}

function Get-GiteaBranchHttp {
  param([string]$Branch)
  if (-not $Branch) { return 0 }
  try {
    $r = Invoke-WebRequest -Uri "$($script:Gitea)/api/v1/repos/$($script:Owner)/$($script:Repo)/branches/$([uri]::EscapeDataString($Branch))" -Headers @{ Authorization = "token $($script:GiteaToken)" } -UseBasicParsing -NoProxy
    return [int]$r.StatusCode
  } catch { return 0 }
}

function Add-GiteaDeployKey {
  param([string]$Title, [string]$PublicKey)
  $body = @{ title = $Title; key = $PublicKey; read_only = $false } | ConvertTo-Json -Compress
  $script:LastErr = ''
  try {
    $r = Invoke-WebRequest -Method Post -Uri "$($script:Gitea)/api/v1/repos/$($script:Owner)/$($script:Repo)/keys" -Headers @{ Authorization = "token $($script:GiteaToken)" } -ContentType 'application/json' -Body $body -UseBasicParsing -NoProxy
    return [int]$r.StatusCode
  } catch {
    $script:LastErr = [string]$_.ErrorDetails.Message
    if (-not $script:LastErr) { $script:LastErr = [string]$_.Exception.Message }
    try { $script:LastErr += " (http=$([int]$_.Exception.Response.StatusCode))" } catch {}
    return 0
  }
}

function Save-E2EResults {
  param([string]$Name = '.e2e-real-results.json')
  $path = Join-Path $script:Root ("storage\$Name")
  $script:Results | ConvertTo-Json -Depth 6 | Set-Content -Path $path -Encoding UTF8
  $pass = @($script:Results | Where-Object { $_.pass }).Count
  $fail = $script:Results.Count - $pass
  Write-Output "=== SUMMARY total=$($script:Results.Count) pass=$pass fail=$fail results=$path ==="
  $script:Results | Where-Object { -not $_.pass } | ForEach-Object { Write-Output "FAIL-DETAIL $($_.id): $($_.detail)" }
  return $fail
}

# ---------------- Dev server lifecycle (port check + npm run dev) ----------------

function Get-MosaicPortOwners {
  $ports = @(8000, 5173)
  $list = @()
  foreach ($p in $ports) {
    $conns = Get-NetTCPConnection -State Listen -LocalPort $p -ErrorAction SilentlyContinue
    foreach ($c in @($conns)) {
      if ($c) {
        $proc = Get-CimInstance Win32_Process -Filter "ProcessId=$($c.OwningProcess)" -ErrorAction SilentlyContinue
        $list += [pscustomobject]@{ Port = $p; LocalAddress = $c.LocalAddress; Pid = $c.OwningProcess; Name = $proc.Name; CommandLine = $proc.CommandLine }
      }
    }
  }
  return $list
}

function Wait-MosaicHealth {
  param([int]$TimeoutSec = 45)
  $deadline = (Get-Date).AddSeconds($TimeoutSec)
  $api = $false; $vite = $false
  while ((Get-Date) -lt $deadline) {
    if (-not $api) {
      $code = (curl.exe -s --noproxy '*' -o NUL -w "%{http_code}" --max-time 3 http://127.0.0.1:8000/up)
      if ($code -eq '200') { $api = $true }
    }
    if (-not $vite) {
      $code = (curl.exe -s --noproxy '*' -o NUL -w "%{http_code}" --max-time 3 http://localhost:5173/@vite/client)
      if ($code -eq '200') { $vite = $true }
    }
    if ($api -and $vite) { return $true }
    Start-Sleep -Seconds 1
  }
  return $false
}

function Ensure-MosaicDevServer {
  param([switch]$StartIfFree, [switch]$RequireFresh)
  $owners = @(Get-MosaicPortOwners)
  if ($owners.Count -gt 0) {
    if ($RequireFresh) {
      Write-Output "Ports 8000/5173 already in use; stop the existing processes first:"
      $owners | ForEach-Object { Write-Output "  port=$($_.Port) pid=$($_.Pid) $($_.Name) :: $($_.CommandLine)" }
      throw 'ports in use'
    }
    Write-Output "Reusing existing Mosaic server on 8000/5173 (owners: $(($owners | ForEach-Object { "$($_.Port)->$($_.Pid)" }) -join ', '))"
    if (-not (Wait-MosaicHealth -TimeoutSec 15)) { throw 'existing server on 8000/5173 is not healthy' }
    return
  }
  if (-not $StartIfFree) { throw 'Mosaic server is not running on 8000/5173' }
  $npm = (Get-Command npm.cmd).Source
  $outLog = Join-Path ([System.IO.Path]::GetTempPath()) 'mosaic-e2e-dev.out.log'
  $errLog = Join-Path ([System.IO.Path]::GetTempPath()) 'mosaic-e2e-dev.err.log'
  $p = Start-Process -FilePath $npm -ArgumentList @('run', 'dev') -WorkingDirectory $script:Root -RedirectStandardOutput $outLog -RedirectStandardError $errLog -PassThru
  $script:DevServerPid = $p.Id
  $script:DevServerStartedByUs = $true
  Write-Output "Started npm run dev pid=$($p.Id) logs=$outLog"
  if (-not (Wait-MosaicHealth -TimeoutSec 45)) {
    Stop-MosaicDevServer
    throw "dev server did not become healthy; see $outLog / $errLog"
  }
  Write-Output 'Health ok: 8000/up=200, localhost:5173/@vite/client=200'
}

function Stop-MosaicDevServer {
  if ($script:DevServerStartedByUs -and $script:DevServerPid) {
    taskkill /PID $script:DevServerPid /T /F 2>&1 | Out-Null
    Start-Sleep -Seconds 2
    $script:DevServerStartedByUs = $false
    $script:DevServerPid = $null
  }
}

# ---------------- Suite: deterministic ----------------

function Invoke-DeterministicSuite {
  param([switch]$SkipFrontend)
  $verify = Join-Path $script:Root 'scripts\verify.ps1'
  $argsList = @('-NoProfile', '-File', $verify)
  if ($SkipFrontend) { $argsList += '-SkipFrontend' }
  & pwsh @argsList
  return $LASTEXITCODE
}

# ---------------- Suite: prep (real LLM provider + agents/team/workflows/docs) ----------------

function Invoke-PrepSuite {
  $ErrorActionPreference = 'Stop'
  Initialize-E2E -Root $script:Root
  if (-not (Test-Path $script:GiteaTokenPath)) { Write-Output 'note: storage/.gitea-e2e-token not found; Gitea suites will fail' }
  $key = (Get-Content (Join-Path $script:Root 'storage\.llm-e2e-key') -Raw).Trim()
  $model = 'sensenova-6.8-flash-lite'
  $email = 'realllm.e2e@mosaic.local'
  $password = 'password123'
  function Must($cond, $msg, $resp) {
    if (-not $cond) { throw "$msg`nHTTP=$($resp.Status) BODY=$($resp.Raw)" }
  }
  $session = New-Object Microsoft.PowerShell.Commands.WebRequestSession
  $login = Invoke-Api POST '/auth/login' -Session $session -Body @{ email = $email; password = $password }
  if ($login.Json.code -eq 0 -and $login.Json.data.bootstrap) { $auth = $login.Json.data; Write-Output "LOGIN reused user=$($auth.user.id)" }
  else {
    $reg = Invoke-Api POST '/auth/register' -Session $session -Body @{ name = 'RealLLM E2E'; email = $email; password = $password; locale = 'zh-CN' }
    Must ($reg.Status -in 200, 201 -and $reg.Json.code -eq 0) 'register failed' $reg
    $auth = $reg.Json.data; Write-Output "REGISTER user=$($auth.user.id)"
  }
  $orgId = [string]$auth.bootstrap.default_organization_id
  $wsId = [string]$auth.bootstrap.default_workspace_id
  $prjId = [string]$auth.bootstrap.default_project_id
  $h = @{ 'X-Organization-ID' = $orgId; 'X-Workspace-ID' = $wsId }
  $suffix = [guid]::NewGuid().ToString('N').Substring(0, 8)

  $sec = Invoke-Api POST '/secrets' -Session $session -ExtraHeaders $h -Body @{ name = "sensenova-e2e-key-$suffix"; provider_type = 'openai'; value = $key }
  Must ($sec.Status -in 200, 201 -and $sec.Json.data.secret_id) 'create secret failed' $sec
  $secretId = [string]$sec.Json.data.secret_id
  Write-Output "SECRET $secretId preview=$($sec.Json.data.masked_preview)"

  $mp = Invoke-Api POST '/model-providers' -Session $session -ExtraHeaders $h -Body @{
    name = "sensenova-e2e-$suffix"; provider_type = 'openai'; base_url = 'https://token.sensenova.cn/v1'; default_model = $model; secret_id = $secretId; is_default = $true
  }
  Must ($mp.Status -in 200, 201 -and $mp.Json.data.id) 'create provider failed' $mp
  $mpId = [string]$mp.Json.data.id
  Write-Output "PROVIDER $mpId model=$model"

  $cat = Invoke-Api GET "/model-providers/$mpId/models" -Session $session -ExtraHeaders $h
  $models = @($cat.Json.data.items | ForEach-Object { $_.id })
  Write-Output "CATALOG status=$($cat.Status) count=$($models.Count) hasModel=$($models -contains $model)"

  function New-Agent([string]$name, [string]$instructions) {
    $r = Invoke-Api POST '/agents' -Session $session -ExtraHeaders $h -Body @{
      name = $name; description = "E2E persona: $name"; instructions = $instructions; model_name = $model; model_provider_id = $mpId
      policies = @{ allowed_tools = @(); max_iterations = 2; max_tokens = 16000; max_duration_sec = 180; max_tool_calls = 0 }
    }
    Must ($r.Json.data.agent.id) "create agent $name failed" $r
    return [string]$r.Json.data.agent.id
  }
  $agtSingle = New-Agent '单智能体-通用' '你是网页内容撰写助手。严格用不超过 300 字的简洁中文输出所要求内容，不要调用工具，不要输出思考过程。'
  $agtWang = New-Agent '需求分析-王二' '你是需求分析师王二。用不超过 300 字把需求拆成 3-5 条验收点，简洁中文输出，不要调用工具。'
  $agtZhang = New-Agent '系统架构师-老张' '你是系统架构师老张。用不超过 300 字给出页面结构要点，简洁中文输出，不要调用工具。'
  $agtXie = New-Agent '研发工程师-小谢' '你是前端研发工程师小谢。用不超过 300 字给出 HTML 结构说明，简洁中文输出，不要调用工具。'
  $agtLiu = New-Agent 'QA测试-刘大脑袋' '你是 QA 工程师刘大脑袋。用不超过 300 字列出 3-5 条验收清单，简洁中文输出，不要调用工具。'

  $team = Invoke-Api POST '/teams' -Session $session -ExtraHeaders $h -Body @{
    workspace_id = $wsId; name = "Mosaic手册团队-$suffix"; description = '三块内容的研发协作团队'; lead_agent_id = $agtWang
    members = @(
      @{ agent_id = $agtWang; responsibility = 'requirements'; enabled = $true },
      @{ agent_id = $agtZhang; responsibility = 'architecture'; enabled = $true },
      @{ agent_id = $agtXie; responsibility = 'development'; enabled = $true },
      @{ agent_id = $agtLiu; responsibility = 'qa'; enabled = $true }
    )
  }
  Must ($team.Json.data.team.id) 'create team failed' $team
  $teamId = [string]$team.Json.data.team.id

  $wfSingle = Invoke-Api POST '/workflows' -Session $session -ExtraHeaders $h -Body @{
    name = "E2E-首页-单智能体自动流转-$suffix"; description = '首页内容：单智能体，自动流转'
    stages = @(@{ name = 'write'; required = $true; stage_role = 'writing'; agent_id = $agtSingle })
  }
  Must ($wfSingle.Json.data.template.id) 'create single workflow failed' $wfSingle
  $wfSingleId = [string]$wfSingle.Json.data.template.id

  $wfManual = Invoke-Api POST '/workflows' -Session $session -ExtraHeaders $h -Body @{
    name = "E2E-手册-暂停修订驳回-$suffix"; description = '暂停/继续/修订/驳回/取消覆盖'
    stages = @(
      @{ name = 'requirements'; required = $true; stage_role = 'planning'; agent_id = $agtWang; pause_after = $true },
      @{ name = 'architecture'; required = $true; stage_role = 'other'; agent_id = $agtZhang; depends_on = @('requirements') },
      @{ name = 'development'; required = $true; stage_role = 'writing'; agent_id = $agtXie; depends_on = @('architecture') },
      @{ name = 'qa_gate'; required = $true; stage_role = 'review'; requires_approval = $true; depends_on = @('development') }
    )
  }
  Must ($wfManual.Json.data.template.id) 'create manual workflow failed' $wfManual
  $wfManualId = [string]$wfManual.Json.data.template.id

  $wfTerm = Invoke-Api POST '/workflows' -Session $session -ExtraHeaders $h -Body @{
    name = "E2E-截图-终止-$suffix"; description = '运行中执行取消/终止'
    stages = @(
      @{ name = 'capture'; required = $true; stage_role = 'writing'; agent_id = $agtXie; pause_after = $true },
      @{ name = 'review'; required = $true; stage_role = 'review'; agent_id = $agtLiu; depends_on = @('capture') }
    )
  }
  Must ($wfTerm.Json.data.template.id) 'create terminate workflow failed' $wfTerm
  $wfTermId = [string]$wfTerm.Json.data.template.id

  function New-Doc([string]$title, [string]$content) {
    $r = Invoke-Api POST '/documents' -Session $session -ExtraHeaders $h -Body @{ project_id = $prjId; title = $title; content = $content }
    Must ($r.Json.data.id) "create doc $title failed" $r
    return [string]$r.Json.data.id
  }
  $docHome = New-Doc "首页需求-index.html-$suffix" 'Mosaic 项目介绍页首页：Hero 区介绍 Mosaic 是什么（AI 团队协作开发平台），三个 CTA（Quick Ask、核心操作手册、主要界面截图），一屏中文介绍，输出 index.html 结构。暗号 SENSE-42 用于校验上下文继承。'
  $docGuide = New-Doc "核心操作手册需求-guide.html-$suffix" '核心操作手册：分三节讲解 Quick Ask、创建团队与工作流、查看任务运行与交付物，输出 guide.html 结构。'
  $docShot = New-Doc "主要界面截图需求-gallery.html-$suffix" '主要界面截图页：首页、任务向导、运行详情、成果库四个界面的截图占位与说明，输出 gallery.html 结构。'

  $state = [ordered]@{
    email = $email; password = $password; org_id = $orgId; ws_id = $wsId; project_id = $prjId
    secret_id = $secretId; provider_id = $mpId; model = $model
    agent_single = $agtSingle; agent_wang = $agtWang; agent_zhang = $agtZhang; agent_xie = $agtXie; agent_liu = $agtLiu
    team_id = $teamId; workflow_single = $wfSingleId; workflow_manual = $wfManualId; workflow_terminate = $wfTermId
    doc_home = $docHome; doc_guide = $docGuide; doc_shot = $docShot; catalog_models = $models; created_at = (Get-Date).ToUniversalTime().ToString('o')
  }
  $state | ConvertTo-Json -Depth 8 | Set-Content -Path $script:StatePath -Encoding UTF8
  Write-Output "PREP-DONE org=$orgId project=$prjId state=$($script:StatePath)"
}

# ---------------- Suite: flows (real LLM golden paths) ----------------

function Submit-CustomMission {
  param([string]$WfId, [string]$Goal, [string]$ProjectId, [array]$Refs = @())
  $body = @{ project_id = $ProjectId; workflow_template_id = $WfId; goal = $Goal; execute_now = $true; scene_type = 'custom' }
  if ($Refs.Count -gt 0) { $body['context_refs'] = $Refs }
  return Invoke-Api POST '/team-missions' -Session $script:Session -ExtraHeaders (OrgHeaders) -Body $body
}

function Invoke-FlowsSuite {
  Initialize-E2E -Root $script:Root
  $st = $script:State
  Login-E2E
  Write-Output "=== LOGIN ok org=$($st.org_id) provider=$($st.provider_id) model=$($st.model) ==="

  Write-Output '--- TC-01 auto-flow (single agent / 首页) ---'
  $sub1 = Submit-CustomMission $st.workflow_single '为 Mosaic 项目介绍页撰写首页 index.html 的内容结构：Hero 区介绍 Mosaic 是什么，并给出三个 CTA（Quick Ask、核心操作手册、主要界面截图）。用中文 Markdown 输出。' $st.project_id @(@{ source_type = 'document'; source_id = $st.doc_home })
  $run1 = [string]$sub1.Json.data.mission_run.id
  if (-not $run1) { Record-Result 'TC-01' $false "status=$($sub1.Status) body=$($sub1.Raw)" }
  else {
    $d1 = Wait-Run $run1 @('completed', 'failed') 180
    $status1 = if ($d1.Json) { [string]$d1.Json.data.mission_run.status } else { 'TIMEOUT' }
    $arts1 = if ($d1.Json) { @($d1.Json.data.artifacts) } else { @() }
    Record-Result 'TC-01' ($status1 -eq 'completed') "run=$run1 status=$status1 artifacts=$($arts1.Count)"
    if ($arts1.Count -gt 0 -and $status1 -eq 'completed') {
      $det = Invoke-Api GET "/artifacts/$($arts1[0].id)" -Session $script:Session -ExtraHeaders (OrgHeaders)
      $body = [string]$det.Json.data.content
      Record-Result 'TC-01b' ($body.Length -gt 40) "len=$($body.Length)"
    }
  }

  Write-Output '--- TC-02 cancel running ---'
  $sub2 = Submit-CustomMission $st.workflow_single '生成首页第二版，用于取消测试。' $st.project_id
  $run2 = [string]$sub2.Json.data.mission_run.id
  if (-not $run2) { Record-Result 'TC-02' $false "status=$($sub2.Status)" }
  else {
    $can2 = Invoke-Api POST "/mission-runs/$run2/cancel" -Session $script:Session -ExtraHeaders (OrgHeaders) -Body @{ reason = 'E2E cancel running' }
    $after2 = Wait-Run $run2 @('cancelled', 'completed', 'failed') 40
    $status2 = if ($after2.Json) { [string]$after2.Json.data.mission_run.status } else { 'TIMEOUT' }
    Record-Result 'TC-02' ($status2 -eq 'cancelled') "cancelHTTP=$($can2.Status) final=$status2 run=$run2"
  }

  Write-Output '--- TC-03 pause->continue->reject ---'
  $sub3 = Submit-CustomMission $st.workflow_manual '撰写核心操作手册 guide.html：Quick Ask、团队与工作流、任务运行与交付物三节。' $st.project_id @(@{ source_type = 'document'; source_id = $st.doc_guide })
  $run3 = [string]$sub3.Json.data.mission_run.id
  if (-not $run3) { Record-Result 'TC-03' $false "status=$($sub3.Status)" }
  else {
    $p3 = Wait-Run $run3 @('paused', 'completed', 'failed') 180
    $s3 = if ($p3.Json) { [string]$p3.Json.data.mission_run.status } else { 'TIMEOUT' }
    $pwi3 = if ($p3.Json) { [string]$p3.Json.data.pause_work_item_id } else { '' }
    Record-Result 'TC-03a' ($s3 -eq 'paused') "status=$s3 pauseWI=$pwi3 run=$run3"
    if ($s3 -eq 'paused') {
      $cont3 = Invoke-Api POST "/mission-runs/$run3/continue" -Session $script:Session -ExtraHeaders (OrgHeaders) -Body @{}
      $w3 = Wait-Run $run3 @('waiting_approval', 'completed', 'failed') 200
      $s3b = if ($w3.Json) { [string]$w3.Json.data.mission_run.status } else { 'TIMEOUT' }
      Record-Result 'TC-03b' ($s3b -in @('waiting_approval', 'completed')) "continueHTTP=$($cont3.Status) status=$s3b"
      if ($s3b -eq 'waiting_approval') {
        $apr = @($w3.Json.data.approvals | Where-Object { $_.status -eq 'pending' })[0]
        if ($apr) {
          $rej = Invoke-Api POST "/approvals/$($apr.id)/decide" -Session $script:Session -ExtraHeaders (OrgHeaders) -Body @{ decision = 'rejected'; note = 'E2E 驳回：手册缺少截图索引' }
          $f3 = Wait-Run $run3 @('failed', 'completed') 40
          $s3c = if ($f3.Json) { [string]$f3.Json.data.mission_run.status } else { 'TIMEOUT' }
          $err3 = if ($f3.Json) { [string]$f3.Json.data.mission_run.error_message } else { '' }
          Record-Result 'TC-03c' ($rej.Status -eq 200 -and $s3c -eq 'failed' -and $err3 -like 'rejected*') "http=$($rej.Status) status=$s3c err=$err3"
        } else { Record-Result 'TC-03c' $false 'none found' }
      }
    }
  }

  Write-Output '--- TC-04 revise/redo ---'
  $sub4 = Submit-CustomMission $st.workflow_manual '生成主要界面截图说明 gallery.html，首次草稿故意偏简短以便修订。' $st.project_id @(@{ source_type = 'document'; source_id = $st.doc_shot })
  $run4 = [string]$sub4.Json.data.mission_run.id
  if (-not $run4) { Record-Result 'TC-04' $false "status=$($sub4.Status)" }
  else {
    $p4 = Wait-Run $run4 @('paused', 'completed', 'failed') 180
    $s4 = if ($p4.Json) { [string]$p4.Json.data.mission_run.status } else { 'TIMEOUT' }
    $pwi4 = if ($p4.Json) { [string]$p4.Json.data.pause_work_item_id } else { '' }
    if ($s4 -eq 'paused') {
      $rv = Invoke-Api POST "/mission-runs/$run4/revise" -Session $script:Session -ExtraHeaders (OrgHeaders) -Body @{ action = 'redo'; note = 'E2E 修订：补充四个界面的截图说明与暗号校验'; target_work_item_id = $pwi4 }
      $p4b = Wait-Run $run4 @('paused', 'waiting_approval', 'completed', 'failed') 90 $pwi4
      $s4b = if ($p4b.Json) { [string]$p4b.Json.data.mission_run.status } else { 'TIMEOUT' }
      $pwi4b = if ($p4b.Json) { [string]$p4b.Json.data.pause_work_item_id } else { '' }
      $round2 = $false
      if ($p4b.Json) { $round2 = @($p4b.Json.data.work_items | Where-Object { $_.round -ge 2 }).Count -gt 0 }
      Record-Result 'TC-04' ($rv.Status -eq 200 -and $round2) "http=$($rv.Status) status=$s4b pwi $pwi4->$pwi4b round2=$round2"
      Invoke-Api POST "/mission-runs/$run4/cancel" -Session $script:Session -ExtraHeaders (OrgHeaders) -Body @{} | Out-Null
    } else { Record-Result 'TC-04' $false "status=$s4" }
  }

  Write-Output '--- TC-05 terminate paused ---'
  $sub5 = Submit-CustomMission $st.workflow_terminate '生成主要界面截图页 gallery.html 的草稿。' $st.project_id @(@{ source_type = 'document'; source_id = $st.doc_shot })
  $run5 = [string]$sub5.Json.data.mission_run.id
  if (-not $run5) { Record-Result 'TC-05' $false "status=$($sub5.Status)" }
  else {
    $p5 = Wait-Run $run5 @('paused', 'completed', 'failed') 180
    $s5 = if ($p5.Json) { [string]$p5.Json.data.mission_run.status } else { 'TIMEOUT' }
    if ($s5 -eq 'paused') {
      $t5 = Invoke-Api POST "/mission-runs/$run5/cancel" -Session $script:Session -ExtraHeaders (OrgHeaders) -Body @{ reason = 'E2E terminate at pause gate' }
      $f5 = Wait-Run $run5 @('cancelled', 'completed', 'failed') 40
      $s5b = if ($f5.Json) { [string]$f5.Json.data.mission_run.status } else { 'TIMEOUT' }
      Record-Result 'TC-05' ($t5.Status -eq 200 -and $s5b -eq 'cancelled') "http=$($t5.Status) final=$s5b run=$run5"
    } else { Record-Result 'TC-05' $false "status=$s5" }
  }

  Write-Output '--- TC-06 real Gitea write-back ---'
  $sfx = [guid]::NewGuid().ToString('N').Substring(0, 6)
  $devPrj = Invoke-Api POST '/projects' -Session $script:Session -ExtraHeaders (OrgHeaders) -Body @{ workspace_id = $st.ws_id; name = "mosaic-intro-html-SSH-$sfx"; kind = 'development'; description = '真实 Gitea 写回 E2E' }
  $devId = [string]$devPrj.Json.data.id
  if (-not $devId) { Record-Result 'TC-06' $false "status=$($devPrj.Status)" }
  else {
    Record-Result 'TC-06a' ($devPrj.Json.data.kind -eq 'development') "kind=$($devPrj.Json.data.kind) id=$devId"
    $dk = Invoke-Api POST '/deploy-credentials' -Session $script:Session -ExtraHeaders (OrgHeaders) -Body @{ scope_type = 'project'; scope_id = $devId; name = 'gitea-e2e-key' }
    $dkId = [string]$dk.Json.data.id; $pub = [string]$dk.Json.data.public_key
    Record-Result 'TC-06b' (-not [string]::IsNullOrEmpty($dkId) -and $pub -like 'ssh-ed25519*') "dk=$dkId"
    $keyHttp = Add-GiteaDeployKey "mosaic-e2e-$dkId" $pub
    Record-Result 'TC-06c' ($keyHttp -in 200, 201) "http=$keyHttp err=$($script:LastErr)"
    $pr = Invoke-Api POST '/project-repos' -Session $script:Session -ExtraHeaders (OrgHeaders) -Body @{ project_id = $devId; clone_url = $script:SshUrl; deploy_credential_id = $dkId }
    $repoId = [string]$pr.Json.data.id
    Record-Result 'TC-06d' (-not [string]::IsNullOrEmpty($repoId)) "http=$($pr.Status) repo=$repoId"
    if ($repoId) {
      Start-Sleep -Seconds 2
      $probe = Invoke-Api POST "/project-repos/$repoId/probe" -Session $script:Session -ExtraHeaders (OrgHeaders)
      Record-Result 'TC-06e' ($probe.Status -eq 200 -and $probe.Json.code -eq 0) "http=$($probe.Status) body=$($probe.Raw)"
      $dev = Invoke-Api POST '/development/team-missions' -Session $script:Session -ExtraHeaders (OrgHeaders) -Body @{ topic = $st.model; project_id = $devId }
      $run6 = [string]$dev.Json.data.mission_run.id
      Record-Result 'TC-06f' (-not [string]::IsNullOrEmpty($run6)) "http=$($dev.Status) run=$run6"
      if ($run6) {
        $w6 = Wait-Run $run6 @('waiting_approval', 'completed', 'failed') 240
        $s6 = if ($w6.Json) { [string]$w6.Json.data.mission_run.status } else { 'TIMEOUT' }
        Record-Result 'TC-06g' ($s6 -in @('waiting_approval', 'completed')) "status=$s6 run=$run6"
        if ($s6 -eq 'waiting_approval') {
          $apr6 = @($w6.Json.data.approvals | Where-Object { $_.status -eq 'pending' })[0]
          if ($apr6) {
            Invoke-Api POST "/approvals/$($apr6.id)/decide" -Session $script:Session -ExtraHeaders (OrgHeaders) -Body @{ decision = 'approved'; note = 'E2E approve for Gitea push' } | Out-Null
            $w6b = Wait-Run $run6 @('completed', 'failed') 40
            $s6 = if ($w6b.Json) { [string]$w6b.Json.data.mission_run.status } else { 'TIMEOUT' }
          }
        }
        if ($s6 -eq 'completed') {
          $push = Invoke-Api POST "/mission-runs/$run6/vcs-push" -Session $script:Session -ExtraHeaders (OrgHeaders) -Body @{}
          $branch = [string]$push.Json.data.branch
          $bh = if ($branch) { Get-GiteaBranchHttp $branch } else { 0 }
          Record-Result 'TC-06h' ($push.Status -eq 200 -and $branch -like 'ai/task-*' -and $bh -eq 200) "http=$($push.Status) branch=$branch giteaHTTP=$bh err=$($push.Json.message)"
        } else { Record-Result 'TC-06h' $false "status=$s6" }
      }
    }
  }
  $fail = Save-E2EResults -Name '.e2e-real-results.json'
  return $fail
}

# ---------------- Suite: custom workflow -> Gitea push ----------------

function Invoke-CustomSuite {
  Initialize-E2E -Root $script:Root
  $st = $script:State
  Login-E2E
  $sfx = [guid]::NewGuid().ToString('N').Substring(0, 6)
  $agt = Invoke-Api POST '/agents' -Session $script:Session -ExtraHeaders (OrgHeaders) -Body @{
    name = "Gitea补丁专员-$sfx"; instructions = '你是前端工程师。先用 artifact.markdown.create 工具创建一个非常小的 unified diff 补丁：新增文件 index.html，内容仅一行 <h1>Mosaic</h1>。工具 name 参数必须填 change.patch，content 参数填这个 6 行 diff 全文。创建后立刻输出"done"并结束，不要输出 diff 正文，不要 push。'
    model_name = $st.model; model_provider_id = $st.provider_id
    policies = @{ allowed_tools = @('artifact.markdown.create'); max_iterations = 2; max_tokens = 16000; max_duration_sec = 180; max_tool_calls = 2 }
  }
  $agtId = [string]$agt.Json.data.agent.id
  Record-Result 'SETUP-agent' (-not [string]::IsNullOrEmpty($agtId)) "agent=$agtId"
  $wf = Invoke-Api POST '/workflows' -Session $script:Session -ExtraHeaders (OrgHeaders) -Body @{
    name = "E2E-Gitea补丁-$sfx"; stages = @(
      @{ name = 'patch'; required = $true; stage_role = 'develop'; agent_id = $agtId },
      @{ name = 'gate'; required = $true; requires_approval = $true; stage_role = 'review' }
    )
  }
  $wfId = [string]$wf.Json.data.template.id
  Record-Result 'SETUP-workflow' (-not [string]::IsNullOrEmpty($wfId)) "wf=$wfId"
  $prjs = Invoke-Api GET '/projects?page=1&page_size=100' -Session $script:Session -ExtraHeaders (OrgHeaders)
  $devId = ''
  foreach ($p in $prjs.Json.data.items) {
    if ($p.kind -eq 'development') {
      $rp = Invoke-Api GET "/project-repos?project_id=$($p.id)" -Session $script:Session -ExtraHeaders (OrgHeaders)
      if (@($rp.Json.data.items).Count -gt 0) { $devId = $p.id; break }
    }
  }
  Record-Result 'SETUP-project' (-not [string]::IsNullOrEmpty($devId)) "dev=$devId"
  if ($agtId -and $wfId -and $devId) {
    $sub = Invoke-Api POST '/team-missions' -Session $script:Session -ExtraHeaders (OrgHeaders) -Body @{
      project_id = $devId; workflow_template_id = $wfId; goal = '生成 index.html 的 unified diff 并保存为 change.patch'; execute_now = $true; scene_type = 'development'
    }
    $rid = [string]$sub.Json.data.mission_run.id
    Record-Result 'G-submit' (-not [string]::IsNullOrEmpty($rid)) "http=$($sub.Status) run=$rid"
    if ($rid) {
      $w = Wait-Run $rid @('waiting_approval', 'completed', 'failed') 200
      Record-Result 'G-run' ($w.Status -in @('waiting_approval', 'completed')) "status=$($w.Status)"
      if ($w.Status -eq 'failed') {
        $d = Invoke-Api GET "/mission-runs/$rid" -Session $script:Session -ExtraHeaders (OrgHeaders)
        Record-Result 'G-error' $false "err=$($d.Json.data.mission_run.error_message)"
      }
      if ($w.Status -eq 'waiting_approval') {
        $apr = @($w.Json.data.approvals | Where-Object { $_.status -eq 'pending' })[0]
        if ($apr) { Invoke-Api POST "/approvals/$($apr.id)/decide" -Session $script:Session -ExtraHeaders (OrgHeaders) -Body @{ decision = 'approved'; note = 'E2E custom push approve' } | Out-Null }
        $w2 = Wait-Run $rid @('completed', 'failed') 40
        Record-Result 'G-approve' ($w2.Status -eq 'completed') "status=$($w2.Status)"
      }
      $fin = Invoke-Api GET "/mission-runs/$rid" -Session $script:Session -ExtraHeaders (OrgHeaders)
      if ([string]$fin.Json.data.mission_run.status -eq 'completed') {
        $arts = @($fin.Json.data.artifacts)
        $cp = @($arts | Where-Object { $_.name -eq 'change.patch' -or $_.artifact_type -eq 'code_patch' })
        Record-Result 'G-patch-artifact' ($cp.Count -gt 0) "artifacts=$($arts.Count) patch=$($cp.Count)"
        $push = Invoke-Api POST "/mission-runs/$rid/vcs-push" -Session $script:Session -ExtraHeaders (OrgHeaders) -Body @{}
        $branch = [string]$push.Json.data.branch
        $bh = if ($branch) { Get-GiteaBranchHttp $branch } else { 0 }
        Record-Result 'G-push' ($push.Status -eq 200 -and $branch -like 'ai/task-*' -and $bh -eq 200) "http=$($push.Status) branch=$branch gitea=$bh msg=$($push.Json.message)"
      }
    }
  }
  $fail = Save-E2EResults -Name '.e2e-real-gitea-custom-results.json'
  return $fail
}

# ---------------- Suite: development preset retry x3 ----------------

function Invoke-RetrySuite {
  Initialize-E2E -Root $script:Root
  $st = $script:State
  Login-E2E
  $prjs = Invoke-Api GET '/projects?page=1&page_size=100' -Session $script:Session -ExtraHeaders (OrgHeaders)
  $devId = ''
  foreach ($prj in $prjs.Json.data.items) {
    if ($prj.kind -ne 'development') { continue }
    $rp = Invoke-Api GET "/project-repos?project_id=$($prj.id)" -Session $script:Session -ExtraHeaders (OrgHeaders)
    if (@($rp.Json.data.items).Count -gt 0) { $devId = $prj.id; break }
  }
  if (-not $devId) { Record-Result 'SETUP-dev-project' $false 'no development project with repo'; return 1 }
  Record-Result 'SETUP-dev-project' $true "dev=$devId"
  for ($attempt = 1; $attempt -le 3; $attempt++) {
    Write-Output "=== attempt $attempt ==="
    $dev = Invoke-Api POST '/development/team-missions' -Session $script:Session -ExtraHeaders (OrgHeaders) -Body @{ topic = "生成三块内容仓库变更 $attempt"; project_id = $devId }
    $rid = [string]$dev.Json.data.mission_run.id
    if (-not $rid) { Record-Result "G-$attempt-submit" $false "http=$($dev.Status) $($dev.Raw)"; continue }
    $w = Wait-Run $rid @('waiting_approval', 'completed', 'failed') 200
    Record-Result "G-$attempt-run" ($w.Status -in @('waiting_approval', 'completed')) "status=$($w.Status) run=$rid"
    if ($w.Status -eq 'failed') {
      $detail = Invoke-Api GET "/mission-runs/$rid" -Session $script:Session -ExtraHeaders (OrgHeaders)
      Write-Output "  err=$($detail.Json.data.mission_run.error_message)"
      continue
    }
    if ($w.Status -eq 'waiting_approval') {
      $apr = @($w.Json.data.approvals | Where-Object { $_.status -eq 'pending' })[0]
      if ($apr) {
        Invoke-Api POST "/approvals/$($apr.id)/decide" -Session $script:Session -ExtraHeaders (OrgHeaders) -Body @{ decision = 'approved'; note = 'E2E approve Gitea push' } | Out-Null
        $w2 = Wait-Run $rid @('completed', 'failed') 40
        Record-Result "G-$attempt-approve" ($w2.Status -eq 'completed') "status=$($w2.Status)"
      }
    }
    $final = Invoke-Api GET "/mission-runs/$rid" -Session $script:Session -ExtraHeaders (OrgHeaders)
    if ([string]$final.Json.data.mission_run.status -eq 'completed') {
      $push = Invoke-Api POST "/mission-runs/$rid/vcs-push" -Session $script:Session -ExtraHeaders (OrgHeaders) -Body @{}
      $branch = [string]$push.Json.data.branch
      $bh = if ($branch) { Get-GiteaBranchHttp $branch } else { 0 }
      Record-Result "G-$attempt-push" ($push.Status -eq 200 -and $branch -like 'ai/task-*' -and $bh -eq 200) "http=$($push.Status) branch=$branch gitea=$bh msg=$($push.Json.message)"
      if ($bh -eq 200) { break }
    }
  }
  $fail = Save-E2EResults -Name '.e2e-real-gitea-results.json'
  return $fail
}

Export-ModuleMember -Function *-*