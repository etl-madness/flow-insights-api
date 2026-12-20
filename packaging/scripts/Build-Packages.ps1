<#
.SYNOPSIS
Cross-builds flow-insights-api binaries and stages platform-specific package assets.
#>
[CmdletBinding()]
param(
    [ValidateSet("stage-all","linux","darwin","freebsd","openbsd","windows","winget","msi","zip","deb","rpm","arch","macos")]
    [string]$Target = "stage-all",
    [ValidateSet("amd64","arm64")]
    [string]$Arch = "amd64",
    [string]$Version = "",
    [string]$Release = "1"
)

$ErrorActionPreference = "Stop"
$ScriptsDir = $PSScriptRoot
$PackagingDir = Split-Path -Parent $ScriptsDir
$RepoRoot = Split-Path -Parent $PackagingDir
$DistDir = Join-Path $PackagingDir "dist"
New-Item -ItemType Directory -Path $DistDir -Force | Out-Null

function Build-Binary([string]$GoOS, [string]$Suffix) {
    Push-Location $RepoRoot
    try {
        $env:CGO_ENABLED = "0"
        $env:GOOS = $GoOS
        $env:GOARCH = $Arch
        $ldflags = "-s -w"
        if ($env:FLOW_EXTRA_LDFLAGS) {
            $ldflags = "$ldflags $env:FLOW_EXTRA_LDFLAGS"
        }
        $out = Join-Path $DistDir "flow-insights-api-$GoOS-$Arch$Suffix"
        go build -trimpath -ldflags="$ldflags" -o $out ./cmd/flow-insights-api
        if ($LASTEXITCODE -ne 0) { throw "go build failed for $GoOS/$Arch" }
        if ($GoOS -eq "windows") {
            $envTemplate = Join-Path $PackagingDir "etc\flow-insights-api\flow-insights-api.env"
            Copy-Item -LiteralPath $envTemplate -Destination (Join-Path $DistDir "flow-insights-api.env.example") -Force
        }
    }
    finally {
        Remove-Item Env:CGO_ENABLED -ErrorAction SilentlyContinue
        Remove-Item Env:GOOS -ErrorAction SilentlyContinue
        Remove-Item Env:GOARCH -ErrorAction SilentlyContinue
        Pop-Location
    }
}

switch ($Target) {
    "linux" { Build-Binary "linux" "" }
    "darwin" { Build-Binary "darwin" "" }
    "freebsd" { Build-Binary "freebsd" "" }
    "openbsd" { Build-Binary "openbsd" "" }
    "windows" { Build-Binary "windows" ".exe" }
    "stage-all" {
        foreach ($os in @("linux","darwin","freebsd","openbsd","windows")) {
            Build-Binary $os $(if ($os -eq "windows") { ".exe" } else { "" })
        }
    }
    "zip" { Build-Binary "windows" ".exe" }
    "winget" { Build-Binary "windows" ".exe" }
    "msi" { Build-Binary "windows" ".exe"; Write-Host "[INFO] Build Windows MSI with WiX using the staged payload under packaging/build/windows-$Arch." }
    "deb" { & (Join-Path $ScriptsDir "build-deb.sh") $Arch }
    "rpm" { & (Join-Path $ScriptsDir "build-rpm.sh") $Arch }
    "arch" { & (Join-Path $ScriptsDir "build-arch.sh") $Arch }
    "macos" { & (Join-Path $ScriptsDir "build-macos-pkg.sh") $Arch }
    default { throw "Unsupported packaging target '$Target'." }
}
