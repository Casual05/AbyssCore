# Cross-build the Linux distribution without overwriting a Windows release.
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
New-Item -ItemType Directory -Force -Path '.tools/tmp' | Out-Null
if (Test-Path -LiteralPath '.tools/go/bin/go.exe') {
    $env:Path = "$pwd\.tools\go\bin;$env:Path"
    $env:GOPATH = "$pwd\.tools\gp"
    $env:GOCACHE = "$pwd\.tools\cache"
}
$env:GOTMPDIR = "$pwd\.tools\tmp"
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
if (!(Test-Path -LiteralPath 'node_modules')) {
    npm.cmd ci
    if ($LASTEXITCODE) { throw 'npm ci failed' }
}
npm.cmd run build
if ($LASTEXITCODE) { throw 'Frontend build failed' }
go test -buildvcs=false -count=1 .
if ($LASTEXITCODE) { throw 'Windows regression tests failed' }
go build -buildvcs=false -o .tools/package-linux.exe ./scripts/package-linux.go
if ($LASTEXITCODE) { throw 'Package tool build failed' }
try {
    $env:GOOS = 'linux'
    go test -buildvcs=false -c -o .tools/abyss-linux-amd64.test .
    if ($LASTEXITCODE) { throw 'Linux test build failed' }
    Write-Output 'Cross-build only. Execute .tools/abyss-linux-amd64.test on Linux x64.'
    go vet -buildvcs=false .
    if ($LASTEXITCODE) { throw 'Linux vet failed' }
    go build -buildvcs=false -trimpath -ldflags="-s -w" -o release/linux-x64/AbyssCore .
    if ($LASTEXITCODE) { throw 'Linux build failed' }
} finally {
    $env:GOOS = 'windows'
}
& ./.tools/package-linux.exe
if ($LASTEXITCODE) { throw 'Linux packaging failed' }
