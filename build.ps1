$ErrorActionPreference='Stop'
Set-Location $PSScriptRoot
New-Item -ItemType Directory -Force -Path release,.tools | Out-Null
if(Test-Path .tools/go/bin/go.exe){
 $env:Path="$pwd\.tools\go\bin;$env:Path"
 $env:GOPATH="$pwd\.tools\gp"
 $env:GOCACHE="$pwd\.tools\cache"
}
$env:CGO_ENABLED='0'
$env:GOARCH='amd64'
if(!(Test-Path node_modules)){ npm.cmd ci; if($LASTEXITCODE){throw 'npm ci'} }
npm.cmd run build
if($LASTEXITCODE){throw 'frontend'}
go tool rsrc -arch amd64 -ico web/AbyssCore.ico -o icon_windows_amd64.syso
if($LASTEXITCODE){throw 'icon'}
go test -buildvcs=false .
if($LASTEXITCODE){throw 'test'}
go build -buildvcs=false -trimpath -ldflags="-s -w" -o release/AbyssCore.exe .
if($LASTEXITCODE){throw 'build'}
Get-FileHash release/AbyssCore.exe
