param(
  [string]$ReleaseDir = (Join-Path $PSScriptRoot '..\release'),
  [string]$Version = '0.1.0-beta.1'
)

$ErrorActionPreference = 'Stop'
$release = [System.IO.Path]::GetFullPath($ReleaseDir)
$appDir = Join-Path $release 'win-unpacked'
if (-not (Test-Path -LiteralPath $appDir -PathType Container)) {
  throw "Portable staging directory was not produced: $appDir"
}

# The Electron main process sees this sibling before it asks Electron for
# userData, so the extracted archive remains self-contained.
New-Item -ItemType File -Force -Path (Join-Path $appDir 'portable.flag') | Out-Null
$archive = Join-Path $release ("VirusAI-Portable-{0}.zip" -f $Version)
if (Test-Path -LiteralPath $archive) {
  Remove-Item -LiteralPath $archive -Force
}
Compress-Archive -Path (Join-Path $appDir '*') -DestinationPath $archive -CompressionLevel Optimal
Write-Host "Created portable archive: $archive"
