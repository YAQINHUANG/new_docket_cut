param(
    [switch]$SkipSync,
    [string]$ProductionCaPath,
    [string]$ProductionHost
)

$ErrorActionPreference = "Stop"
$repo = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$capCli = Join-Path $repo "node_modules/.bin/cap.cmd"
$androidDir = Join-Path $repo "android"
$manifestPath = Join-Path $androidDir "app/src/main/AndroidManifest.xml"
$mainTemplate = Join-Path $repo "docs/l-11-android/network_security_config.main.xml"
$debugTemplate = Join-Path $repo "docs/l-11-android/network_security_config.debug.xml"
$productionTemplate = Join-Path $repo "docs/l-11-android/network_security_config.production.xml"
$productionCaDestination = Join-Path $androidDir "app/src/main/res/raw/production_ca.pem"

if (-not (Test-Path -LiteralPath $capCli -PathType Leaf)) { throw "Capacitor CLI not found" }
if (-not (Test-Path -LiteralPath $mainTemplate -PathType Leaf)) { throw "main security template missing" }
if (-not (Test-Path -LiteralPath $debugTemplate -PathType Leaf)) { throw "debug security template missing" }
if (-not (Test-Path -LiteralPath $productionTemplate -PathType Leaf)) { throw "production security template missing" }

$hasProductionCaPath = -not [string]::IsNullOrWhiteSpace($ProductionCaPath)
$hasProductionHost = -not [string]::IsNullOrWhiteSpace($ProductionHost)
if ($hasProductionCaPath -xor $hasProductionHost) {
    throw "ProductionCaPath and ProductionHost must be provided together"
}
if (-not $hasProductionCaPath -and (Test-Path -LiteralPath $productionCaDestination -PathType Leaf)) {
    throw "stale production CA found; provide ProductionCaPath and ProductionHost explicitly"
}

$productionConfig = $null
if ($hasProductionCaPath) {
    if (-not (Test-Path -LiteralPath $ProductionCaPath -PathType Leaf)) {
        throw "production CA file missing"
    }
    if ($ProductionHost.Length -gt 253 -or $ProductionHost -notmatch '^[A-Za-z0-9.-]+$') {
        throw "ProductionHost must be a DNS name or IPv4 address without a scheme or port"
    }
    foreach ($label in $ProductionHost.Split('.')) {
        if ($label.Length -lt 1 -or $label.Length -gt 63 -or $label -notmatch '^[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?$') {
            throw "ProductionHost contains an invalid DNS/IP label"
        }
    }
    $productionCa = Get-Content -LiteralPath $ProductionCaPath -Raw
    $beginMarker = '-----BEGIN CERTIFICATE-----'
    $endMarker = '-----END CERTIFICATE-----'
    if ([regex]::Matches($productionCa, [regex]::Escape($beginMarker)).Count -ne 1 -or
        [regex]::Matches($productionCa, [regex]::Escape($endMarker)).Count -ne 1 -or
        $productionCa.IndexOf($beginMarker, [StringComparison]::Ordinal) -gt $productionCa.IndexOf($endMarker, [StringComparison]::Ordinal)) {
        throw "production CA must contain exactly one PEM certificate"
    }
    if ($productionCa -match '-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----|-----END [A-Z0-9 ]*PRIVATE KEY-----') {
        throw "production CA must not contain a private key"
    }
    $certificate = $null
    try {
        $certificate = [System.Security.Cryptography.X509Certificates.X509Certificate2]::CreateFromPem($productionCa)
        if ($null -eq $certificate -or [string]::IsNullOrWhiteSpace($certificate.Subject)) {
            throw "empty X.509 certificate"
        }
    }
    catch {
        throw "production CA is not a valid X.509 PEM certificate"
    }
    finally {
        if ($null -ne $certificate) { $certificate.Dispose() }
    }
    $productionConfig = Get-Content -LiteralPath $productionTemplate -Raw
    if ($productionConfig -notmatch '__PRODUCTION_HOST__' -or $productionConfig -notmatch '@raw/production_ca') {
        throw "production security template placeholders missing"
    }
    $productionConfig = $productionConfig.Replace('__PRODUCTION_HOST__', $ProductionHost)
}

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
if ($hasProductionCaPath) {
    $productionRawDir = Split-Path -Parent $productionCaDestination
    New-Item -ItemType Directory -Path $productionRawDir -Force | Out-Null
    Copy-Item -LiteralPath $ProductionCaPath -Destination $productionCaDestination -Force
    Set-Content -LiteralPath (Join-Path $mainResDir "network_security_config.xml") -Value $productionConfig -Encoding utf8
}
else {
    Copy-Item -LiteralPath $mainTemplate -Destination (Join-Path $mainResDir "network_security_config.xml") -Force
}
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
if ($hasProductionCaPath) {
    Write-Output "android_bootstrap_production_ca=CONFIGURED"
    Write-Output "android_bootstrap_production_host=$ProductionHost"
}
else {
    Write-Output "android_bootstrap_production_ca=NOT_PROVIDED"
}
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
