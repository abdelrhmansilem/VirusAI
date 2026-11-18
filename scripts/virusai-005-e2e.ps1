<#
.SYNOPSIS
  Isolated verification harness for phase 005 (providers, curated skills, MCP servers).
  Foundation task P005-T01. Every later phase-005 verification task runs on THIS harness.

.DESCRIPTION
  Builds a SECOND VirusAI engine into D:\Temp\opencode\virusai-005 and runs a
  build -> auth-init -> health -> cleanup lifecycle under strict isolation.

  The live instance on 8790/8791/8792 is NEVER restarted, reconfigured, or read
  for its DSN. The only live contact is a read-only TCP listen probe of
  127.0.0.1:8792, recorded BEFORE and AFTER the run as the isolation proof.

  Mirrors D:\Temp\opencode\virusai-p4a\e2e.ps1 and the recipe in
  specs/005-providers-skills/plan.md Sec 6 / specs/008-backend-hardening/plan.md Sec 6.

STOP CONDITIONS (mandatory - read before running):
  1. Stop at the FIRST environmental failure. Do not switch tools to hunt a
     bypass. A single copy-pastable hand-back command is printed at each stop.
     Stops on: isolated ports busy, go build failure, missing
     binary / pg_ctl / cluster, engine exits early, no setup token, auth-init
     or health not 200, or ports not released after cleanup.
  2. No external host. All sinks are local (127.0.0.1 engine; later tasks use
     local httptest/TCP stubs). No scanner, no brute force, no retries past the
     stated control-vs-attack diff.
  3. Local probes use an HttpClient with UseProxy = $false so an inherited
     HTTP(S)_PROXY cannot turn a direct loopback hit into a gate decision. For
     gate-authoritative tests (T-03 / FR-007) clear NO_PROXY and use non-loopback
     hosts per HANDOVER.md -- a loopback "health 200 through proxy" is NOT proof.
     This harness clears NO_PROXY/no_proxy in its own process for that reason.
  4. Clear inherited VIRUSAI_PG_DSN and VIRUSAI_SECRET_KEY before launch; the
     isolated engine must never be pointed at the live cluster.
  5. Kill ONLY the isolated postmaster: stop the engine by its own PID, then
     pg_ctl -D <root>\data\pg stop -m immediate. NEVER kill postgres.exe by
     name (FR-A incident: an over-broad pattern killed the live cluster).
  6. Skills are COPIED (not symlinked) to <root>\skills; VIRUSAI_SKILL_DIR points
     to the copy, never to <repo>\skills directly.

.PARAMETER Password
  Local test password for /api/auth/init. Sentinel value only, never a real
  secret. Default 'V005-Evidence-2026!x'.

.EXAMPLE
  powershell -NoProfile -ExecutionPolicy Bypass -File scripts\virusai-005-e2e.ps1
#>
param(
    [string]$Password = 'V005-Evidence-2026!x'
)

$ErrorActionPreference = 'Stop'
$repo   = 'D:\Security\VirusHunt\VirusAI'
$root   = 'D:\Temp\opencode\virusai-005'
$bin    = Join-Path $root 'virusai.exe'
$data   = Join-Path $root 'data'
$keyDir = Join-Path $root 'keys'
$skillCopy = Join-Path $root 'skills'
$outLog = Join-Path $root 'engine.out'
$errLog = Join-Path $root 'engine.err'
$pgCtl  = Join-Path $repo 'pgsql\bin\pg_ctl.exe'
$base   = 'http://127.0.0.1:8890'

$script:failures = 0
$script:stopped  = $false
$script:proc     = $null
$script:token    = $null
$script:before8792 = ''
$script:after8792  = ''

Add-Type -AssemblyName System.Net.Http
$handler = [System.Net.Http.HttpClientHandler]::new()
$handler.UseProxy = $false
$http = [System.Net.Http.HttpClient]::new($handler)
$http.Timeout = [TimeSpan]::FromSeconds(60)

function Api {
    param([string]$Method, [string]$Path, $Body)
    $req = [System.Net.Http.HttpRequestMessage]::new([System.Net.Http.HttpMethod]::new($Method), ($base + $Path))
    if ($script:token) {
        $req.Headers.Authorization = [System.Net.Http.Headers.AuthenticationHeaderValue]::new('Bearer', $script:token)
    }
    if ($null -ne $Body) {
        $json = if ($Body -is [string]) { $Body } else { $Body | ConvertTo-Json -Compress -Depth 5 }
        $req.Content = [System.Net.Http.StringContent]::new($json, [System.Text.Encoding]::UTF8, 'application/json')
    }
    $resp = $http.SendAsync($req).Result
    $text = $resp.Content.ReadAsStringAsync().Result
    [pscustomobject]@{ Status = [int]$resp.StatusCode; Body = $text }
}

function Check {
    param([bool]$Condition, [string]$Label, [string]$Detail)
    if ($Condition) {
        Write-Output "PASS  $Label"
    } else {
        Write-Output "FAIL  $Label :: $Detail"
        $script:failures++
    }
}

# Read-only probe: which PIDs are listening on the live PG port. Never reads a DSN.
function Get-Live8792 {
    $c = @(Get-NetTCPConnection -State Listen -LocalPort 8792 -ErrorAction SilentlyContinue)
    if ($c.Count -eq 0) { return '' }
    (($c | ForEach-Object { $_.OwningProcess } | Sort-Object -Unique) -join ',')
}

function Stop-Env {
    param([string]$Reason, [string]$Command)
    $script:stopped = $true
    Write-Output "STOP  $Reason"
    Write-Output "HAND-BACK COMMAND (copy/paste): $Command"
    throw "environmental stop: $Reason"
}

function Get-LogTail {
    param([int]$Count = 40)
    if (-not (Test-Path $errLog)) { return '(no engine.err)' }
    ((Get-Content $errLog -Tail $Count) -join ' | ')
}

function Invoke-Cleanup {
    Write-Output '== stop and clean up (isolated cluster only) =='
    if ($script:proc -and -not $script:proc.HasExited) {
        Stop-Process -Id $script:proc.Id -Force -ErrorAction SilentlyContinue
        Start-Sleep -Seconds 2
    }
    $clusterUp = (@(Get-NetTCPConnection -State Listen -LocalPort 8892 -ErrorAction SilentlyContinue).Count -gt 0)
    $pidFile = Join-Path $data 'pg\postmaster.pid'
    if ($clusterUp -or (Test-Path $pidFile)) {
        $ctlOut = (& $pgCtl -D (Join-Path $data 'pg') stop -m immediate 2>&1 | ForEach-Object { "$_" }) -join ' | '
        Write-Output "pg_ctl stop -m immediate: $ctlOut"
        Start-Sleep -Seconds 2
    } else {
        Write-Output 'pg_ctl stop -m immediate: skipped (no isolated listener / postmaster.pid)'
    }
    foreach ($p in 8890, 8891, 8892) {
        $still = (@(Get-NetTCPConnection -State Listen -LocalPort $p -ErrorAction SilentlyContinue).Count -gt 0)
        Check (-not $still) "port $p released" 'still listening after cleanup'
    }
    Write-Output ("engine log tail: " + (Get-LogTail -Count 4))
    Remove-Item $data -Recurse -Force -ErrorAction SilentlyContinue
    Check (-not (Test-Path $data)) 'isolated data dir removed' $data
    $script:after8792 = Get-Live8792
    if ($script:before8792) {
        Check ($script:after8792 -ne '' -and $script:after8792 -eq $script:before8792) `
            'isolation: live 8792 still listening, same PID(s)' `
            "before=$($script:before8792) after=$($script:after8792)"
    } else {
        # live was DOWN at start (e.g. host restarted the desktop app). Isolation
        # proof then = this harness never STARTED it: it must still be down now.
        Check ($script:after8792 -eq '') `
            'isolation: live 8792 still down (never started by this harness)' `
            "before=<down> after=$($script:after8792)"
    }
    Write-Output "isolation probe 8792: before=$($script:before8792) after=$($script:after8792)"
}

Write-Output '=== phase 005 isolated harness ==='
Write-Output "repo=$repo root=$root"

try {
    # --- isolation PRE-condition: live instance must be up; isolated ports free ---
    Write-Output '== isolation probe BEFORE (read-only) =='
    $script:before8792 = Get-Live8792
    Write-Output "live 8792 PID(s)=$($script:before8792)"
    if (-not $script:before8792) {
        # Live instance not running (host may have stopped the desktop app).
        # This does NOT block isolated work: the isolation proof becomes
        # "live stays down - never started/touched by this harness", asserted
        # again in cleanup. Do NOT start or restart the live instance here.
        Write-Output 'NOTE: live 8792 is DOWN at start; isolation proof = it stays down (never started by this harness).'
    }
    $busy = @(Get-NetTCPConnection -State Listen -LocalPort 8890, 8891, 8892 -ErrorAction SilentlyContinue)
    Check ($busy.Count -eq 0) 'isolated ports 8890/8891/8892 free before start' `
        (($busy | ForEach-Object { $_.LocalPort }) -join ',')
    if ($busy.Count -gt 0) {
        Stop-Env -Reason 'isolated ports busy - refusing to touch a foreign process' `
            -Command 'Get-NetTCPConnection -State Listen -LocalPort 8890,8891,8892 | Select-Object LocalPort,OwningProcess'
    }

    # --- prepare isolated root, fresh key dir, COPIED skills ---
    Write-Output '== prepare isolated root =='
    New-Item -ItemType Directory -Force -Path $root | Out-Null
    Remove-Item $data, $keyDir, $outLog, $errLog -Recurse -Force -ErrorAction SilentlyContinue
    Remove-Item $skillCopy -Recurse -Force -ErrorAction SilentlyContinue
    New-Item -ItemType Directory -Force -Path $keyDir | Out-Null
    if (Test-Path (Join-Path $repo 'skills')) {
        Copy-Item -Path (Join-Path $repo 'skills') -Destination $root -Recurse -Force
        Check (Test-Path (Join-Path $skillCopy 'api-recon\SKILL.md')) 'curated skills copied (not symlinked)' $skillCopy
    } else {
        Write-Output 'NOTE  repo skills/ not present; VIRUSAI_SKILL_DIR will be skipped'
    }

    # --- build isolated binary with isolated caches ---
    Write-Output '== build =='
    $env:GOMODCACHE = 'D:\Temp\gopath\pkg\mod'
    $env:GOCACHE = 'D:\Temp\gocache'
    & 'C:\Program Files\Go\bin\go.exe' build -o $bin ./cmd/virusai
    Check ($LASTEXITCODE -eq 0) 'go build ./cmd/virusai' "exit $LASTEXITCODE"
    if ($LASTEXITCODE -ne 0 -or -not (Test-Path $bin)) {
        Stop-Env -Reason 'go build failed - no isolated binary' `
            -Command 'cd D:\Security\VirusHunt\VirusAI; $env:GOMODCACHE="D:\Temp\gopath\pkg\mod"; $env:GOCACHE="D:\Temp\gocache"; & "C:\Program Files\Go\bin\go.exe" build -o D:\Temp\opencode\virusai-005\virusai.exe ./cmd/virusai'
    }
    Write-Output ("binary: {0} ({1} bytes)" -f $bin, (Get-Item $bin).Length)
    if (-not (Test-Path $pgCtl)) {
        Stop-Env -Reason 'pg_ctl.exe missing - cannot guarantee isolated-cluster cleanup' `
            -Command "Test-Path '$pgCtl'"
    }

    # --- env isolation: clear inherited DSN/secret, isolate keys + skills, clear NO_PROXY ---
    Remove-Item Env:VIRUSAI_PG_DSN -ErrorAction SilentlyContinue
    Remove-Item Env:VIRUSAI_SECRET_KEY -ErrorAction SilentlyContinue
    $env:VIRUSAI_JWT_KEY_DIR = $keyDir
    if (Test-Path $skillCopy) { $env:VIRUSAI_SKILL_DIR = $skillCopy } else { Remove-Item Env:VIRUSAI_SKILL_DIR -ErrorAction SilentlyContinue }
    $env:NO_PROXY = ''
    $env:no_proxy = ''
    Write-Output "VIRUSAI_JWT_KEY_DIR=$($env:VIRUSAI_JWT_KEY_DIR)"
    Write-Output "VIRUSAI_SKILL_DIR=$($env:VIRUSAI_SKILL_DIR)"

    # --- start isolated engine: only -data / -pg-port give it its own cluster ---
    Write-Output '== start isolated engine (8890/8891/8892, fresh cluster) =='
    $script:proc = Start-Process -FilePath $bin -WorkingDirectory $root -PassThru -WindowStyle Hidden `
        -RedirectStandardOutput $outLog -RedirectStandardError $errLog `
        -ArgumentList @('-addr', '127.0.0.1:8890', '-proxy', '127.0.0.1:8891', '-pg-port', '8892',
                        '-data', $data, '-pg-home', (Join-Path $repo 'pgsql'))
    Write-Output ("pid: {0}" -f $script:proc.Id)

    $setupToken = $null
    $deadline = (Get-Date).AddSeconds(180)
    $up = $false
    while ((Get-Date) -lt $deadline) {
        Start-Sleep -Milliseconds 750
        if ($script:proc.HasExited) {
            Stop-Env -Reason "engine exited early (code $($script:proc.ExitCode))" `
                -Command "Get-Content '$errLog' -Tail 60"
        }
        if (Test-Path $errLog) {
            $log = Get-Content $errLog -Raw
            if ($log -match 'Setup token for the /setup page: ([0-9a-f]{32})') { $setupToken = $Matches[1] }
        }
        try {
            $probe = Api 'GET' '/api/health' $null
            if ($probe.Status -eq 200) { $up = $true; break }
        } catch { }
    }
    Check $up 'GET /api/health == 200 (isolated engine up)' "not up within 180s; $(Get-LogTail)"
    if (-not $up) {
        Stop-Env -Reason 'isolated engine did not become healthy' -Command "Get-Content '$errLog' -Tail 60"
    }
    Check ([bool]$setupToken) 'setup token captured from stderr' 'no 32-hex setup token found'
    if (-not $setupToken) {
        Stop-Env -Reason 'setup token not printed - cannot init auth' -Command "Get-Content '$errLog' -Tail 60"
    }

    # --- auth init + explicit health / auth-status probes ---
    Write-Output '== auth init + probes =='
    $init = Api 'POST' '/api/auth/init' @{ password = $Password; setup_token = $setupToken }
    Check ($init.Status -eq 200) 'POST /api/auth/init' "status=$($init.Status) body=$($init.Body)"
    if ($init.Status -ne 200) {
        Stop-Env -Reason 'auth init failed - isolated engine not claimed' -Command "Get-Content '$errLog' -Tail 60"
    }
    $script:token = ($init.Body | ConvertFrom-Json).token
    Check ([bool]$script:token) 'auth token returned' 'no token field in init response'

    $hp = Api 'GET' '/api/health' $null
    $hpOk = $false
    try { $hpOk = ($hp.Status -eq 200 -and ($hp.Body | ConvertFrom-Json).ok -eq $true) } catch { }
    Check $hpOk 'health probe GET /api/health 200 {"ok":true}' "status=$($hp.Status) body=$($hp.Body)"

    $st = Api 'GET' '/api/auth/status' $null
    $stOk = $false
    try { $stOk = ($st.Status -eq 200 -and ($st.Body | ConvertFrom-Json).initialized -eq $true) } catch { }
    Check $stOk 'GET /api/auth/status initialized=true' "status=$($st.Status) body=$($st.Body)"
}
catch {
    if (-not $script:stopped) {
        $script:stopped = $true
        Write-Output "ABORT  $_"
    }
}
finally {
    Invoke-Cleanup
}

$code = if ($script:failures -gt 0 -or $script:stopped) { 1 } else { 0 }
Write-Output "RESULT failures=$($script:failures) stopped=$($script:stopped) exit=$code"
exit $code
