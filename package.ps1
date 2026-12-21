param([switch]$LinuxSourceOnly)
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$version = (Get-Content package.json -Raw -Encoding UTF8 | ConvertFrom-Json).version
if ($version -notmatch '^\d+\.\d+\.\d+$') { throw 'Invalid package version' }
$exe = 'release/AbyssCore.exe'
$out = if ($LinuxSourceOnly) { 'release/linux-x64' } else { "release/v$version" }
New-Item -ItemType Directory -Force -Path $out | Out-Null
$win = "$out/AbyssCore-$version-win-x64.zip"
$src = "$out/AbyssCore-$version-source.zip"
if (!$LinuxSourceOnly) {
    if (!(Test-Path $exe)) { throw 'Run build.ps1 first' }
    $hash = (Get-FileHash $exe).Hash
    Set-Content release/SHA256.txt "$hash  AbyssCore.exe" -Encoding ascii
    Copy-Item -LiteralPath '模拟体验.cmd','部署说明.md' -Destination release
    Compress-Archive -LiteralPath $exe,'release/SHA256.txt','部署说明.md','模拟体验.cmd','CHANGELOG.md','LICENSE' -DestinationPath $win -Force
}

# Only include the reviewed source files. Never archive a working directory recursively.
$files = @(
 'scripts/icon.mjs','web/AbyssCore.ico','web/abyss.svg','web/touch.png','docs/abyss.png',
 '.gitignore','LICENSE','README.md','CHANGELOG.md','docs/dashboard.png','部署说明.md','模拟体验.cmd',
 'docs/screenshots/server-settings.png','docs/screenshots/players.png','docs/screenshots/console.png',
 'docs/screenshots/workshop.png','docs/screenshots/logs.png','docs/screenshots/ep-check.png',
 'docs/screenshots/batch-delete.png','docs/screenshots/campaigns.png',
 'docs/screenshots/mobile-overview.png','docs/screenshots/mobile-console.png','docs/screenshots/mobile-mods.png',
 'build.ps1','package.ps1','go.mod','go.sum','package.json','package-lock.json',
 'tsconfig.json','vite.config.ts','index.html','demo.xml',
 'campaign.go','campaign_actions.go','campaign_watch.go','workshop.go','web/Campaigns.vue','campaign_test.go','workshop_test.go',
 'ep.go','ep_release.go','ep_install.go','ep_test.go','web/EPInstaller.vue','settings.go','permissions.go','logs.go','mods.go','performance.go','features_test.go','app_test.go','console_encoding.go','console_encoding_test.go','files.go','game.go',
 'main.go','opencode.go','pack.go','paths.go','pty_windows.go','tasks.go','upgrade_test.go',
 '.gitattributes','build-linux.ps1','build-linux.sh','scripts/package-linux.go','scripts/export-linux-guide.ps1',
 'Linux改写/abyss-core.service','Linux改写/check-linux.sh','Linux改写/Linux部署说明.md','Linux改写/移植核验.md','Linux改写/面板预览.png','Linux改写/Linux路径设置.png','Linux改写/手机路径设置.png',
 'Linux改写/Linux面板使用说明.md','Linux改写/实时控制台.png',
 'ep_linux.go','ep_linux_test.go','ep_windows_test.go','platform_linux.go','platform_windows.go',
 'platform_linux_test.go','server_integration_linux_test.go','pty_linux.go','pty_linux_test.go','secrets_linux.go',
 'tests/platform.ts','tests/panel.spec.ts','tests/setup.spec.ts','tests/linux.spec.ts',
 'web/api.ts','web/App.vue','web/CommandInput.vue','web/commands.ts','web/Confirm.vue','web/LogKindFilter.vue',
 'web/europa.png','web/Jump.vue','web/LogHistory.vue','web/LogReport.vue','web/main.ts','web/Sea.vue','web/ServerEditor.vue',
 'web/serverFields.json','web/PerformanceChart.vue','web/Spark.vue','web/style.css','web/TerminalText.vue'
)
Add-Type -AssemblyName System.IO.Compression.FileSystem
$stream = [IO.File]::Create((Join-Path $PSScriptRoot $src))
try {
    $zip = [IO.Compression.ZipArchive]::new($stream, [IO.Compression.ZipArchiveMode]::Create)
    try {
        foreach ($name in $files) {
            $path = Join-Path $PSScriptRoot $name
            [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip,$path,$name) | Out-Null
        }
    } finally { $zip.Dispose() }
} finally { $stream.Dispose() }
if ($LinuxSourceOnly) {
    $digest = (Get-FileHash -LiteralPath $src).Hash.ToLowerInvariant()
    [IO.File]::WriteAllText((Join-Path $PSScriptRoot "$src.sha256"), "$digest  $([IO.Path]::GetFileName($src))`n", [Text.Encoding]::ASCII)
    Get-Content -LiteralPath "$src.sha256"
    return
}
Get-FileHash -LiteralPath $win,$src | ForEach-Object {
    "$($_.Hash)  $([IO.Path]::GetFileName($_.Path))"
} | Set-Content "$out/SHA256SUMS.txt" -Encoding ascii
Get-Content "$out/SHA256SUMS.txt"
