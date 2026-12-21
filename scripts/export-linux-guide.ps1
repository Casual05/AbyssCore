#requires -Version 7.0
# Rebuild the offline manual from the project Markdown and verified screenshots.
# No web requests or Node packages are required.
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$docs = Join-Path $root 'Linux改写'
$out = Join-Path $root 'release/linux-x64'
$version = (Get-Content -LiteralPath (Join-Path $root 'package.json') -Raw -Encoding utf8 | ConvertFrom-Json).version
if ($version -notmatch '^\d+\.\d+\.\d+$') { throw 'Invalid version' }
$inputPath = Join-Path $docs 'Linux面板使用说明.md'
$manual = (ConvertFrom-Markdown -LiteralPath $inputPath).Html
$deployment = Get-Content -LiteralPath (Join-Path $docs 'Linux部署说明.md') -Raw -Encoding utf8
$service = [regex]::Match($deployment, '(?ms)^## 可选的 systemd 托管.*?(?=^## |\z)').Value
if (!$service) { throw "Cannot find the systemd section" }
$appendix = (ConvertFrom-Markdown -InputObject $service).Html -replace '<h2 [^>]+>[^<]+</h2>', '<h2 id="systemd"><span>附</span>安装 systemd 服务</h2>'
$manual = $manual -replace '<h1 [^>]+>[^<]+</h1>', ''
$links = [System.Collections.Generic.List[string]]::new()
$manual = [regex]::Replace($manual, '<h2 id="[^"]+">(\d+) ([^<]+)</h2>', {
    param($m)
    $number = $m.Groups[1].Value
    $title = $m.Groups[2].Value
    $label = $number.PadLeft(2, '0')
    $links.Add(('<a href="#part-{0}"><span>{1}</span>{2}</a>' -f $number, $label, $title))
    return ('<h2 id="part-{0}"><span>{1}</span>{2}</h2>' -f $number, $label, $title)
})
if (!$links.Count) { throw 'No numbered chapters found' }
$links.Add('<a href="#systemd"><span>附</span>安装 systemd 服务</a>')
$nav = $links -join [Environment]::NewLine
$manual = $manual -replace '第 (\d+) 节，','<a href="#part-$1">第 $1 节</a>，'
$manual = $manual -replace '第 5、6 节，','<a href="#part-5">第 5 节</a>、<a href="#part-6">第 6 节</a>，'
$manual = $manual -replace '第 7、8 节，','<a href="#part-7">第 7 节</a>、<a href="#part-8">第 8 节</a>，'
$manual = $manual.Replace([uri]::EscapeDataString('Linux部署说明.md'), '#systemd')
$manual = [regex]::Replace($manual, '<a href="[^"]+\.png">查看手机路径设置示例</a></p>', '</p><details><summary>展开手机路径设置示例</summary><img class="phone" alt="手机浏览器中的 Linux 路径表单" src="手机路径设置.png" /></details>')
$manual = [regex]::Replace($manual, '<p>(<img [^>]+>)</p>', '<figure>$1</figure>')
$manual = [regex]::Replace($manual, '(?s)<table>.*?</table>', {
    param($table)
    $labels = [regex]::Matches($table.Value, '<th>([^<]+)</th>')
    $i = [ref]0
    return [regex]::Replace($table.Value, '<td>', {
        param($cell)
        $label = $labels[$i.Value % $labels.Count].Groups[1].Value
        $i.Value++
        return ('<td data-label="{0}">' -f $label)
    })
})
$manual += $appendix
# Keep only the section IDs used by navigation, avoiding auto-generated duplicates.
$manual = $manual -replace '<h3 id="[^"]+">', '<h3>'
$manual = [regex]::Replace($manual, 'src="([^"]+\.png)"', {
    param($m)
    $name = [uri]::UnescapeDataString($m.Groups[1].Value)
    if ($name -notin '面板预览.png','Linux路径设置.png','实时控制台.png','手机路径设置.png') { throw "Unexpected screenshot $name" }
    $data = [Convert]::ToBase64String([IO.File]::ReadAllBytes((Join-Path $docs $name)))
    return 'src="data:image/png;base64,' + $data + '"'
})
if ($manual -match '(?:src|href)="(?!data:image/|#|https://127\.0\.0\.1:)') { throw 'Broken offline link' }
$logo = [Convert]::ToBase64String([IO.File]::ReadAllBytes((Join-Path $root 'web/abyss.svg')))
$html = @"
<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'">
<title>深渊中枢 · Linux 面板使用说明</title>
<style>
:root{--ink:#182f42;--muted:#536c79;--edge:#dae5e9;--blue:#0a2031;--teal:#006f70;--pale:#eaf7f5}
*{box-sizing:border-box}
body{margin:0;background:#f1f6f8;color:var(--ink);font:16px/1.8 "PingFang SC","Microsoft YaHei","Noto Sans CJK SC",sans-serif}
a{color:var(--teal);text-underline-offset:4px;text-decoration-thickness:1px}
a:hover{color:#00575d}
a:focus-visible,summary:focus-visible{outline:3px solid #07bdb3;outline-offset:3px}
.layout{display:grid;grid-template-columns:268px minmax(0,1fr);max-width:1260px;margin:auto;align-items:start}
aside{position:sticky;top:0;max-height:100vh;overflow:auto;padding:44px 20px}
.brand{display:flex;align-items:center;gap:12px;color:var(--ink);font-weight:750;font-size:21px;line-height:1.3;text-decoration:none}
.brand small{display:block;font:600 10px/1.5 system-ui;letter-spacing:.17em;color:var(--muted)}
.tag{font-size:12px;letter-spacing:.12em;color:var(--muted);margin:35px 0 10px}
nav a{display:flex;align-items:baseline;gap:10px;padding:10px 0;border-bottom:1px solid var(--edge);text-decoration:none;color:var(--ink);font-size:14px}
nav a:hover{color:var(--teal);background:#e7f1f2}
nav span{font:600 12px/1.5 ui-monospace,monospace;color:var(--teal)}
main{min-width:0;background:white;padding:46px clamp(26px,5vw,76px) 70px;overflow-wrap:anywhere;box-shadow:0 10px 50px #1237550a}
header{border-bottom:2px solid var(--teal);padding-bottom:20px;margin-bottom:24px}
header div{font:650 13px/1.5 system-ui;letter-spacing:.09em;color:var(--teal)}
h1,h2,h3{color:var(--blue);line-height:1.4;text-wrap:balance}
h1{margin:9px 0 0;font-size:clamp(30px,3vw,42px);letter-spacing:-.02em}
h2{margin:60px 0 20px;border-top:1px solid var(--edge);padding-top:28px;font-size:26px;scroll-margin-top:18px}
h2 span{display:inline-block;color:var(--teal);font:650 17px/1.5 ui-monospace,monospace;min-width:2.1em}
h3{font-size:20px;margin:32px 0 12px}
p,ol,ul,figure{margin:16px 0}
ol,ul{padding-left:1.6em}
li{margin-bottom:8px}
li::marker{color:var(--teal);font-weight:650}
strong{color:var(--blue)}
em{font-style:normal;font-size:14px;color:var(--muted)}
code{font: .91em/1.6 "Cascadia Mono","SFMono-Regular",Consolas,monospace;color:#075c64;background:#edf5f6;border-radius:4px;padding:2px 4px;overflow-wrap:anywhere}
pre{border-radius:9px;background:var(--blue);padding:17px 20px;white-space:pre-wrap;overflow-wrap:anywhere;tab-size:4}
pre code{background:none;padding:0;color:#d9fffa;font-size:14px}
blockquote{background:var(--pale);border-left:4px solid #099891;margin:24px 0;padding:1px 20px;color:#1c5456}
table{width:100%;border-collapse:collapse;line-height:1.65;font-size:15px;margin:22px 0 30px}
th,td{text-align:left;vertical-align:top;border-bottom:1px solid var(--edge);padding:12px 14px}
th{background:#e8f2f3;color:#1e515b;font-weight:650}
td:first-child{font-weight:600;color:var(--blue);width:26%}
th:first-child,td:first-child{padding-left:10px}
figure{margin-top:26px}
figure img,details img{display:block;width:100%;height:auto;border-radius:9px}
details{border:1px solid var(--edge);border-radius:8px;padding:10px 14px;margin:18px 0}
summary{color:var(--teal);font-weight:600;cursor:pointer}
.phone{max-width:380px;margin:16px auto 4px}
footer{border-top:1px solid var(--edge);margin-top:44px;padding-top:16px;color:var(--muted);font-size:14px;display:flex;justify-content:space-between;gap:15px}
@media(max-width:950px){.layout{display:block}aside{position:static;max-height:none;padding:22px 6vw}.brand img{width:38px;height:38px}.brand{font-size:18px}.tag{margin:20px 0 6px}nav{display:grid;grid-template-columns:1fr 1fr;gap:0 22px}main{padding:30px 6vw 45px}}
@media(max-width:650px){body{font-size:15px}.tag{margin:16px 0 3px}nav{gap:0 14px}nav a{gap:6px;font-size:13px;line-height:1.45;padding:9px 0}h2{font-size:21px;margin-top:42px}h3{font-size:18px}pre{padding:14px}pre code{font-size:13px}table,tbody,tr,td{display:block}thead{position:absolute;width:1px;height:1px;overflow:hidden;clip-path:inset(50%)}tr{border-bottom:1px solid var(--edge);padding:10px 0}td,td:first-child{padding:4px 0;width:auto;border:0}td:first-child{font-size:16px}td:not(:first-child)::before{content:attr(data-label);font-size:12px;color:var(--teal);display:block;margin-bottom:3px}}
@media print{body{font-size:10.5pt;background:white}.layout{display:block}aside{display:none}main{padding:0;box-shadow:none}header{margin:0}h1{font-size:25pt}h2{margin-top:22pt;font-size:16pt;padding-top:14pt}h3{font-size:13pt}h1,h2,h3{break-after:avoid}p,li{orphans:3;widows:3}pre,blockquote,tr,figure{break-inside:avoid}pre{background:white;border:1px solid #bac8ca}pre code{color:var(--ink)}figure img{max-height:168mm;object-fit:contain}table{font-size:10pt}details,footer{display:none}a{color:inherit}}
</style>
</head>
<body id="top">
<div class="layout">
<aside>
<a class="brand" href="#top"><img width="46" height="46" alt="" src="data:image/svg+xml;base64,$logo"><span>深渊中枢<small>ABYSS CORE</small></span></a>
<div class="tag">服主手册 · 目录</div>
<nav aria-label="章节导航">$nav</nav>
</aside>
<main>
<header><div>ABYSS CORE　/　LINUX X64　·　V$version</div><h1>Linux 面板使用说明</h1></header>
$manual
<footer><span>深渊中枢 · Linux x64</span><a href="#top">返回目录 ↑</a></footer>
</main>
</div>
</body>
</html>
"@
New-Item -ItemType Directory -Force -Path $out | Out-Null
$dest = Join-Path $out 'Linux面板使用说明.html'
[IO.File]::WriteAllText($dest, $html, [Text.UTF8Encoding]::new($false))
Write-Output $dest
