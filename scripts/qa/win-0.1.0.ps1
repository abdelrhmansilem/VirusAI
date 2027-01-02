# 023 T002: reproduce five of the 0.1.0-beta.1 issues on Windows, one function each.
#
#   pwsh -File scripts/qa/win-0.1.0.ps1 [-Engine http://127.0.0.1:8790] [-Proxy 127.0.0.1:8791] [-Standalone <exe>] [-PortableDir <dir>]
#
#   -Engine        the running 0.1.0-beta.1 engine
#   -Proxy         the recording proxy, default 127.0.0.1:8791 - a DIFFERENT port
#                  from the engine: on 0.1.0-beta.1 the engine listens on 8790 and
#                  the proxy on 8791, so using the engine port as the proxy never
#                  reaches the gate at all
#   -Standalone    the 0.1.0-beta.1 standalone/portable exe, for issues 4 and 10
#   -PortableDir   an EMPTY directory the portable run may use (default: a temp dir)
#
# Each check prints REPRODUCED when the bug is there, FIXED when it is not, and
# SKIP when the input it needs was not supplied. Nothing here is destructive: it
# never stops a process it did not start, and it writes only inside -PortableDir.
#
# Exit: 0 when every check that could run was reproduced, 1 when one came back
# FIXED, 2 on a usage error.
[CmdletBinding()]
param(
  [string]$Engine = "http://127.0.0.1:8790",
  [string]$Proxy = "127.0.0.1:8791",
  [string]$Standalone = "",
  [string]$PortableDir = ""
)

$ErrorActionPreference = "Stop"
if (-not $PortableDir) {
  $PortableDir = Join-Path ([System.IO.Path]::GetTempPath()) ("virusai-qa-" + [guid]::NewGuid().ToString("N"))
  New-Item -ItemType Directory -Path $PortableDir | Out-Null
  $script:CleanPortable = $true
}
$script:Fails = 0

function Report($name, $state, $detail) {
  "{0,-42} {1,-11} {2}" -f $name, $state, $detail
  if ($state -eq "FIXED") { $script:Fails++ }
}

function Get-StatusCode([scriptblock]$call) {
  # 000 means the request never got an answer, which every caller treats as SKIP
  # rather than as evidence either way.
  try { return [string](& $call).StatusCode } catch {
    if ($_.Exception.Response) { return [string][int]$_.Exception.Response.StatusCode }
    return "000"
  }
}

# Issue 1: the proxy answered 403 to everything, including an in-scope target.
function Test-Issue1Proxy403 {
  $code = Get-StatusCode {
    Invoke-WebRequest -Uri "http://example.com/" -Proxy ("http://" + $Proxy) -TimeoutSec 10 -UseBasicParsing
  }
  switch ($code) {
    "403" { Report "issue 1: proxy blocks everything" REPRODUCED "proxied request -> 403" }
    "000" { Report "issue 1: proxy blocks everything" SKIP "no proxy listening on $Proxy (pass -Proxy)" }
    default { Report "issue 1: proxy blocks everything" FIXED "proxied request -> $code" }
  }
}

# Issue 2: the repeater failed on external targets; on 0.1.0-beta.1 the
# server-side endpoint is absent, which is the same failure seen from the API.
function Test-Issue2Repeater {
  $body = '{"raw":"GET / HTTP/1.1\r\nHost: example.com\r\n\r\n","target":"https://example.com"}'
  $code = Get-StatusCode {
    Invoke-WebRequest -Uri "$Engine/api/proxy/repeater" -Method Post -Body $body -ContentType "application/json" -TimeoutSec 10 -UseBasicParsing
  }
  switch ($code) {
    "404" { Report "issue 2: repeater on external targets" REPRODUCED "no server-side repeater (HTTP 404)" }
    "405" { Report "issue 2: repeater on external targets" REPRODUCED "no server-side repeater (HTTP 405)" }
    "200" { Report "issue 2: repeater on external targets" FIXED "server-side repeater answered 200" }
    default { Report "issue 2: repeater on external targets" SKIP "engine not reachable (HTTP $code)" }
  }
}

# Issue 4: portable mode wrote the raw desktop token to engine.log.
function Test-Issue4TokenInLog {
  if (-not $Standalone) { Report "issue 4: raw token in engine.log" SKIP "no -Standalone given"; return }
  $log = Join-Path $PortableDir "data\engine.log"
  $proc = Start-Process -FilePath $Standalone -ArgumentList @("--data", $PortableDir) -PassThru -WindowStyle Hidden
  $waited = 0
  while ($waited -lt 20 -and -not (Test-Path $log)) { Start-Sleep -Seconds 1; $waited++ }
  if (-not $proc.HasExited) { Stop-Process -Id $proc.Id -Force -ErrorAction SilentlyContinue }
  if (-not (Test-Path $log)) { Report "issue 4: raw token in engine.log" SKIP "the portable run wrote no engine.log"; return }
  if (Select-String -Path $log -Pattern '(token|jwt|bearer)[^A-Za-z0-9]{0,4}[A-Za-z0-9._-]{16,}' -Quiet) {
    Report "issue 4: raw token in engine.log" REPRODUCED "a token-shaped string is in the log"
  } else {
    Report "issue 4: raw token in engine.log" FIXED "no token-shaped string in the log"
  }
}

# Issue 5: on Linux the first tab ran PowerShell. On Windows the correct default
# IS PowerShell, so the fixture asserts the resolved profile is not a POSIX shell.
function Test-Issue5TerminalProfile {
  $code = Get-StatusCode { Invoke-WebRequest -Uri "$Engine/api/pty/profiles" -TimeoutSec 10 -UseBasicParsing }
  if ($code -ne "200") { Report "issue 5: terminal profile on Windows" SKIP "no /api/pty/profiles on this build (HTTP $code)"; return }
  $body = (Invoke-WebRequest -Uri "$Engine/api/pty/profiles" -TimeoutSec 10 -UseBasicParsing).Content
  if ($body -match '(?i)powershell') {
    Report "issue 5: terminal profile on Windows" FIXED "the engine resolves a powershell profile"
  } else {
    Report "issue 5: terminal profile on Windows" REPRODUCED "no powershell profile resolved on windows"
  }
}

# Issue 10: a second instance exited with no window and no message. That needs a
# FIRST instance running - a single process has no conflict to find.
function Test-Issue10SilentSecondInstance {
  if (-not $Standalone) { Report "issue 10: silent second instance" SKIP "no -Standalone given"; return }
  $first = Join-Path $PortableDir "first"
  $second = Join-Path $PortableDir "second"
  New-Item -ItemType Directory -Force -Path $first, $second | Out-Null
  $firstOut = Join-Path $PortableDir "first.out"
  $p1 = Start-Process -FilePath $Standalone -ArgumentList @("--data", $first) -PassThru -WindowStyle Hidden -RedirectStandardOutput $firstOut -RedirectStandardError "$firstOut.err"
  $waited = 0
  while ($waited -lt 20) {
    try { Invoke-WebRequest -Uri "$Engine/api/health" -TimeoutSec 2 -UseBasicParsing | Out-Null; break } catch { Start-Sleep -Seconds 1; $waited++ }
  }
  if ($p1.HasExited) {
    Report "issue 10: silent second instance" SKIP "the first instance did not stay up (see $firstOut)"
    return
  }
  $secondOut = Join-Path $PortableDir "second.out"
  $p2 = Start-Process -FilePath $Standalone -ArgumentList @("--data", $second) -PassThru -WindowStyle Hidden -RedirectStandardOutput $secondOut -RedirectStandardError "$secondOut.err"
  Start-Sleep -Seconds 5
  if (-not $p2.HasExited) {
    Stop-Process -Id $p2.Id -Force -ErrorAction SilentlyContinue
    Report "issue 10: silent second instance" FIXED "the second instance stayed up while the first was running"
  } else {
    $said = ((Test-Path $secondOut) -and ((Get-Item $secondOut).Length -gt 0)) -or ((Test-Path "$secondOut.err") -and ((Get-Item "$secondOut.err").Length -gt 0))
    if ($said) { Report "issue 10: silent second instance" FIXED "exited with a message" }
    else { Report "issue 10: silent second instance" REPRODUCED "exited with nothing on screen while the first was running" }
  }
  if (-not $p1.HasExited) { Stop-Process -Id $p1.Id -Force -ErrorAction SilentlyContinue }
}

"0.1.0-beta.1 reproduction, windows - engine $Engine"
""
Test-Issue1Proxy403
Test-Issue2Repeater
Test-Issue4TokenInLog
Test-Issue5TerminalProfile
Test-Issue10SilentSecondInstance
""
if ($script:Fails -gt 0) {
  "::error::$($script:Fails) issue(s) came back FIXED: this build is not the 0.1.0-beta.1 these fixtures describe."
  exit 1
}
"every issue that could run was reproduced. The ones marked SKIP need their input to run."
if ($script:CleanPortable) { Remove-Item -Recurse -Force $PortableDir -ErrorAction SilentlyContinue }
exit 0
