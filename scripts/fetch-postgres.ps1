# Fetches the PostgreSQL server binaries that VirusAI ships with.
#
# Source: io.zonky.test:embedded-postgres-binaries-windows-amd64 (Maven Central).
# The jar contains a single .txz archive with a relocatable PostgreSQL tree.
# Result: <repo>\pgsql\{bin,lib,share} — the engine looks for it next to itself.
#
# Usage:  powershell -ExecutionPolicy Bypass -File scripts\fetch-postgres.ps1
#         powershell ... -Version 16.16.0 -Dest D:\Security\VirusHunt\VirusAI\pgsql
#
# Why Python for the .txz: Windows' bsdtar ships without the xz filter
# ("Can't initialize filter; unable to run program \"xz -d\""), and 7-Zip is not
# guaranteed on a target box. CPython's tarfile reads .txz natively (lzma), and
# py -3 is already a build requirement for this project.

[CmdletBinding()]
param(
  [string]$Version = "16.16.0",
  [string]$Dest = ""
)

$repo = if ($PSScriptRoot) { Split-Path -Parent $PSScriptRoot } else { (Get-Location).Path }
if (-not $Dest) { $Dest = Join-Path $repo "pgsql" }

$ErrorActionPreference = "Stop"
$artifact = "embedded-postgres-binaries-windows-amd64-$Version.jar"
$url = "https://repo1.maven.org/maven2/io/zonky/test/postgres/embedded-postgres-binaries-windows-amd64/$Version/$artifact"
$cache = Join-Path $repo ".cache\pg"
$jar = Join-Path $cache $artifact

function Need($cmd) { if (-not (Get-Command $cmd -ErrorAction SilentlyContinue)) { throw "missing tool: $cmd" } }

Need tar
New-Item -ItemType Directory -Force -Path $cache | Out-Null

# The zonky Windows binaries link the VC++ 2015-2022 runtime (vcruntime140.dll,
# plus msvcp140/vcruntime140_1 via the shipped wx tools) but do not bundle it;
# on clean machines postgres fails to start with no visible error. Vendor the
# redistributable DLLs (scripts\vc-redist\x64 — Microsoft's Distributable Code
# license permits bundling) into bin\ both for fresh fetches and for trees
# fetched before this fix existed.
$vcRedist = Join-Path $repo "scripts\vc-redist\x64"
foreach ($dll in @("vcruntime140.dll", "vcruntime140_1.dll", "msvcp140.dll")) {
  $src = Join-Path $vcRedist $dll
  $dst = Join-Path $Dest "bin\$dll"
  if ((Test-Path $src) -and -not (Test-Path $dst)) {
    Copy-Item $src $dst
    Write-Host "bundled VC runtime: $dll"
  }
}

if (Test-Path (Join-Path $Dest "bin\postgres.exe")) {
  Write-Host "postgres binaries already present: $Dest\bin\postgres.exe"
  exit 0
}

if (-not (Test-Path $jar)) {
  Write-Host "downloading $url"
  # Invoke-WebRequest is slow on large files; curl.exe ships with Windows 10+.
  if (Get-Command curl.exe -ErrorAction SilentlyContinue) {
    & curl.exe -L --fail --retry 3 --progress-bar -o $jar $url
  } else {
    Invoke-WebRequest -Uri $url -OutFile $jar -UseBasicParsing
  }
}

$stage = Join-Path $cache "stage"
if (Test-Path $stage) { Remove-Item $stage -Recurse -Force }
New-Item -ItemType Directory -Force -Path $stage | Out-Null

Write-Host "unpacking jar"
# Expand-Archive refuses a .jar (Windows PowerShell 5.1 accepts only .zip), and the
# jar is a plain zip. bsdtar reads both, so use it first and fall back to a copy.
& tar -xf $jar -C $stage
if ($LASTEXITCODE -ne 0) {
  $asZip = [IO.Path]::ChangeExtension($jar, ".zip")
  Copy-Item $jar $asZip -Force
  Expand-Archive -Path $asZip -DestinationPath $stage -Force
}
$txz = Get-ChildItem $stage -Filter *.txz | Select-Object -First 1
if (-not $txz) { throw "no .txz inside $jar" }

New-Item -ItemType Directory -Force -Path $Dest | Out-Null
Write-Host "extracting $($txz.Name) -> $Dest"

$py = Get-Command py -ErrorAction SilentlyContinue
if ($py) {
  # -3 picks any Python 3; tarfile opens r:xz through the stdlib lzma module.
  # The snippet lives in a file: Windows PowerShell 5.1 strips embedded double
  # quotes when it builds a native command line, so `py -c "..."` arrives mangled.
  $helper = Join-Path $cache "untxz.py"
  @'
import sys, tarfile
with tarfile.open(sys.argv[1], "r:xz") as t:
    t.extractall(sys.argv[2])
'@ | Set-Content -Path $helper -Encoding ASCII
  & py -3 $helper $txz.FullName $Dest
  if ($LASTEXITCODE -ne 0) { throw "python tarfile failed with $LASTEXITCODE" }
} else {
  # Last resort: bsdtar with an external xz on PATH.
  & tar -xJf $txz.FullName -C $Dest
  if ($LASTEXITCODE -ne 0) { throw "tar failed with $LASTEXITCODE (needs xz on PATH, or install Python 3)" }
}

if (-not (Test-Path (Join-Path $Dest "bin\postgres.exe"))) { throw "postgres.exe missing after extract" }
Write-Host "ok: $Dest"
& (Join-Path $Dest "bin\postgres.exe") --version
