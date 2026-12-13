# Build trmm-mcp using the repository VERSION and embed build provenance.
[CmdletBinding()]
param(
    [string]$Output = "",
    [switch]$Race,
    [switch]$RequireClean,
    [switch]$RequireTag
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
    if (-not $Output) { $Output = Join-Path $root "bin" }
    New-Item -ItemType Directory -Force -Path $Output | Out-Null

    $versionPath = Join-Path $root "VERSION"
    if (-not (Test-Path $versionPath)) { throw "VERSION file is missing." }
    $version = (Get-Content $versionPath -Raw).Trim()
    $semver = '^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$'
    if ($version -notmatch $semver) { throw "VERSION '$version' is not valid SemVer." }

    $commit = "unknown"
    $dirty = "unknown"
    $tag = ""
    if (Test-Path (Join-Path $root ".git")) {
        $commitOutput = & git rev-parse --short=12 HEAD 2>$null
        if ($LASTEXITCODE -eq 0 -and $commitOutput) { $commit = "$commitOutput".Trim() }

        $status = & git status --porcelain --untracked-files=normal 2>$null
        if ($LASTEXITCODE -eq 0) {
            $dirty = if ($status) { "true" } else { "false" }
        }

        $tagOutput = & git tag --points-at HEAD 2>$null
        if ($LASTEXITCODE -eq 0 -and $tagOutput) { $tag = "$tagOutput".Trim() }
    }

    if ($RequireClean -and $dirty -ne "false") {
        throw "A clean Git working tree is required (dirty state: $dirty)."
    }
    if ($RequireTag) {
        if ($tag -ne "v$version") {
            throw "HEAD must be tagged v$version; detected tag: '$tag'."
        }
        if ($dirty -ne "false") { throw "A tagged release build requires a clean working tree." }
    }

    $date = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
    $ldflags = "-s -w -X github.com/coff33ninja/trmm-mcp/internal/version.Version=$version " +
               "-X github.com/coff33ninja/trmm-mcp/internal/version.Commit=$commit " +
               "-X github.com/coff33ninja/trmm-mcp/internal/version.Date=$date " +
               "-X github.com/coff33ninja/trmm-mcp/internal/version.Dirty=$dirty"

    $exe = Join-Path $Output "trmm-mcp.exe"
    $buildArgs = @("build")
    if ($Race) { $buildArgs += "-race" }
    $buildArgs += @("-trimpath", "-ldflags", $ldflags, "-o", $exe, "./cmd/trmm-mcp")

    Write-Host "Building trmm-mcp $version (commit=$commit, dirty=$dirty)"
    & go @buildArgs
    if ($LASTEXITCODE -ne 0) { throw "go build failed with exit code $LASTEXITCODE" }

    $size = [math]::Round((Get-Item $exe).Length / 1MB, 2)
    Write-Host "Done: $exe ($size MB)"
}
finally {
    Pop-Location
}
