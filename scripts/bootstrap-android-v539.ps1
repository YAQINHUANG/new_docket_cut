param(
    [switch]$SkipSync
)

$ErrorActionPreference = "Stop"
$repo = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$capCli = Join-Path $repo "node_modules/.bin/cap.cmd"
$androidDir = Join-Path $repo "android"
$manifestPath = Join-Path $androidDir "app/src/main/AndroidManifest.xml"
$mainTemplate = Join-Path $repo "docs/l-11-android/network_security_config.main.xml"
$debugTemplate = Join-Path $repo "docs/l-11-android/network_security_config.debug.xml"

if (-not (Test-Path -LiteralPath $capCli -PathType Leaf)) { throw "Capacitor CLI not found" }
if (-not (Test-Path -LiteralPath $mainTemplate -PathType Leaf)) { throw "main security template missing" }
if (-not (Test-Path -LiteralPath $debugTemplate -PathType Leaf)) { throw "debug security template missing" }

if (-not (Test-Path -LiteralPath (Join-Path $androidDir "gradlew.bat") -PathType Leaf)) {
    Push-Location -LiteralPath $repo
    try {
        & $capCli add android *> $null
        if ($LASTEXITCODE -ne 0) { throw "Capacitor add android failed" }
    }
    finally { Pop-Location }
}

$mainResDir = Join-Path $androidDir "app/src/main/res/xml"
$debugResDir = Join-Path $androidDir "app/src/debug/res/xml"
New-Item -ItemType Directory -Path $mainResDir, $debugResDir -Force | Out-Null
Copy-Item -LiteralPath $mainTemplate -Destination (Join-Path $mainResDir "network_security_config.xml") -Force
Copy-Item -LiteralPath $debugTemplate -Destination (Join-Path $debugResDir "network_security_config.xml") -Force

if (-not (Test-Path -LiteralPath $manifestPath -PathType Leaf)) { throw "Android manifest missing after bootstrap" }
$manifest = Get-Content -LiteralPath $manifestPath -Raw
# 归一化既有属性，避免旧工程中的 true 或重复属性绕过安全基线。
$manifest = [regex]::Replace($manifest, '\s+android:networkSecurityConfig\s*=\s*"[^"]*"', '')
$manifest = [regex]::Replace($manifest, "\s+android:networkSecurityConfig\s*=\s*'[^']*'", '')
$manifest = [regex]::Replace($manifest, '\s+android:usesCleartextTraffic\s*=\s*"[^"]*"', '')
$manifest = [regex]::Replace($manifest, "\s+android:usesCleartextTraffic\s*=\s*'[^']*'", '')
$manifest = $manifest -replace '<application\b', '<application android:networkSecurityConfig="@xml/network_security_config" android:usesCleartextTraffic="false"'
Set-Content -LiteralPath $manifestPath -Value $manifest -Encoding utf8

$mainConfig = Get-Content -LiteralPath (Join-Path $mainResDir "network_security_config.xml") -Raw
$debugConfig = Get-Content -LiteralPath (Join-Path $debugResDir "network_security_config.xml") -Raw
if ($mainConfig -match 'cleartextTrafficPermitted="true"' -or $debugConfig -match 'cleartextTrafficPermitted="true"') {
    throw "Android security config enables cleartext traffic"
}
if ($mainConfig -match 'certificates src="user"') { throw "release security config must not trust user CA" }
if ([regex]::Matches($manifest, 'android:networkSecurityConfig="@xml/network_security_config"').Count -ne 1) { throw "Android manifest network security config must appear exactly once" }
if ([regex]::Matches($manifest, 'android:usesCleartextTraffic="false"').Count -ne 1) { throw "Android manifest cleartext gate must appear exactly once" }
Write-Output "android_bootstrap_security=PASS"
Write-Output "android_bootstrap_manifest=$manifestPath"
Write-Output "android_bootstrap_main_config=$(Join-Path $mainResDir 'network_security_config.xml')"
Write-Output "android_bootstrap_debug_config=$(Join-Path $debugResDir 'network_security_config.xml')"

if (-not $SkipSync) {
    Push-Location -LiteralPath $repo
    try {
        & $capCli sync android *> $null
        if ($LASTEXITCODE -ne 0) { throw "Capacitor sync failed" }
    }
    finally { Pop-Location }
    Write-Output "android_bootstrap_sync=PASS"
}
