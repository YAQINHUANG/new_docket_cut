$ErrorActionPreference = "Stop"

Describe "bootstrap-android-v539 生产 CA 契约" {
    $fixtureRoot = $null

    BeforeEach {
        $fixtureRoot = Join-Path ([IO.Path]::GetTempPath()) ("bootstrap-android-v539-" + [guid]::NewGuid().ToString("N"))
        $fixtureScripts = Join-Path $fixtureRoot "scripts"
        $fixtureDocs = Join-Path $fixtureRoot "docs/l-11-android"
        $fixtureAndroid = Join-Path $fixtureRoot "android/app/src/main"
        $fixtureDebug = Join-Path $fixtureRoot "android/app/src/debug"
        New-Item -ItemType Directory -Path $fixtureScripts, $fixtureDocs, $fixtureAndroid, $fixtureDebug -Force | Out-Null

        Copy-Item -LiteralPath (Join-Path $PSScriptRoot "bootstrap-android-v539.ps1") -Destination (Join-Path $fixtureScripts "bootstrap-android-v539.ps1")
        Copy-Item -LiteralPath (Join-Path $PSScriptRoot "../docs/l-11-android/network_security_config.main.xml") -Destination (Join-Path $fixtureDocs "network_security_config.main.xml")
        Copy-Item -LiteralPath (Join-Path $PSScriptRoot "../docs/l-11-android/network_security_config.debug.xml") -Destination (Join-Path $fixtureDocs "network_security_config.debug.xml")
        Set-Content -LiteralPath (Join-Path $fixtureDocs "network_security_config.production.xml") -Value @'
<?xml version="1.0" encoding="utf-8"?>
<network-security-config>
  <domain-config cleartextTrafficPermitted="false">
    <domain includeSubdomains="true">__PRODUCTION_HOST__</domain>
    <trust-anchors>
      <certificates src="system" />
      <certificates src="@raw/production_ca" />
    </trust-anchors>
  </domain-config>
  <base-config cleartextTrafficPermitted="false">
    <trust-anchors><certificates src="system" /></trust-anchors>
  </base-config>
</network-security-config>
'@ -Encoding utf8
        New-Item -ItemType Directory -Path (Join-Path $fixtureRoot "node_modules/.bin"), (Join-Path $fixtureRoot "android/app/src/main/res/raw") -Force | Out-Null
        Set-Content -LiteralPath (Join-Path $fixtureRoot "node_modules/.bin/cap.cmd") -Value "@echo off`r`nexit /b 0" -Encoding ascii
        Set-Content -LiteralPath (Join-Path $fixtureRoot "android/gradlew.bat") -Value "@echo off`r`nexit /b 0" -Encoding ascii
        Set-Content -LiteralPath (Join-Path $fixtureRoot "android/app/src/main/AndroidManifest.xml") -Value '<manifest xmlns:android="http://schemas.android.com/apk/res/android"><application android:label="fixture" /></manifest>' -Encoding utf8
    }

    AfterEach {
        if ($fixtureRoot -and (Test-Path -LiteralPath $fixtureRoot)) {
            Remove-Item -LiteralPath $fixtureRoot -Recurse -Force
        }
    }

    function Invoke-FixtureBootstrap {
        param([string[]]$Arguments)

        $script = Join-Path $fixtureRoot "scripts/bootstrap-android-v539.ps1"
        $output = (& pwsh -NoProfile -File $script @Arguments 2>&1 | Out-String)
        [pscustomobject]@{
            ExitCode = $LASTEXITCODE
            Output = $output
        }
    }

    function New-FixtureCertificate {
        param([string]$Path)

        $rsa = [System.Security.Cryptography.RSA]::Create(2048)
        try {
            $request = [System.Security.Cryptography.X509Certificates.CertificateRequest]::new(
                "CN=bootstrap-fixture",
                $rsa,
                [System.Security.Cryptography.HashAlgorithmName]::SHA256,
                [System.Security.Cryptography.RSASignaturePadding]::Pkcs1
            )
            $certificate = $request.CreateSelfSigned(
                [datetimeoffset]::UtcNow.AddMinutes(-1),
                [datetimeoffset]::UtcNow.AddDays(1)
            )
            try {
                Set-Content -LiteralPath $Path -Value $certificate.ExportCertificatePem() -Encoding ascii
            }
            finally {
                $certificate.Dispose()
            }
        }
        finally {
            $rsa.Dispose()
        }
    }

    It "使用生产 CA 和主机参数生成 host-scoped 配置" {
        $caPath = Join-Path $fixtureRoot "fixture-ca.pem"
        New-FixtureCertificate -Path $caPath
        $fixtureCertificate = [System.Security.Cryptography.X509Certificates.X509Certificate2]::CreateFromPem((Get-Content -LiteralPath $caPath -Raw))
        $fixtureCertificate.Subject | Should Match "bootstrap-fixture"
        $fixtureCertificate.Dispose()

        $result = Invoke-FixtureBootstrap @(
            "-SkipSync",
            "-ProductionCaPath", $caPath,
            "-ProductionHost", "nas.example.ts.net"
        )

        if ($result.ExitCode -ne 0) { throw "bootstrap failed: $($result.Output)" }
        $result.ExitCode | Should Be 0
        $result.Output | Should Match "android_bootstrap_production_ca=CONFIGURED"
        $rawPath = Join-Path $fixtureRoot "android/app/src/main/res/raw/production_ca.pem"
        Test-Path -LiteralPath $rawPath -PathType Leaf | Should Be $true
        (Get-Content -LiteralPath $rawPath -Raw) | Should Match "-----BEGIN CERTIFICATE-----"
        (Get-Content -LiteralPath $rawPath -Raw) | Should Not Match "PRIVATE KEY"
        $mainConfig = Get-Content -LiteralPath (Join-Path $fixtureRoot "android/app/src/main/res/xml/network_security_config.xml") -Raw
        $mainConfig | Should Match "nas\.example\.ts\.net"
        $mainConfig | Should Match "@raw/production_ca"
        $mainConfig | Should Not Match 'certificates src="user"'
        $mainConfig | Should Not Match 'cleartextTrafficPermitted="true"'
    }

    It "未提供 CA 时保持 system-only 并报告 NOT_PROVIDED" {
        $result = Invoke-FixtureBootstrap @("-SkipSync")

        $result.ExitCode | Should Be 0
        $result.Output | Should Match "android_bootstrap_production_ca=NOT_PROVIDED"
        Test-Path -LiteralPath (Join-Path $fixtureRoot "android/app/src/main/res/raw/production_ca.pem") | Should Be $false
        $mainConfig = Get-Content -LiteralPath (Join-Path $fixtureRoot "android/app/src/main/res/xml/network_security_config.xml") -Raw
        $mainConfig | Should Match 'certificates src="system"'
        $mainConfig | Should Not Match "@raw/production_ca"
    }

    It "无参数但发现遗留生产 CA 时 fail-closed" {
        $rawPath = Join-Path $fixtureRoot "android/app/src/main/res/raw/production_ca.pem"
        Set-Content -LiteralPath $rawPath -Value "stale fixture" -Encoding ascii

        $result = Invoke-FixtureBootstrap @("-SkipSync")

        $result.ExitCode | Should Not Be 0
        $result.Output | Should Match "stale|遗留|ProductionCa"
    }

    It "拒绝只提供一个生产 CA 参数" {
        $caPath = Join-Path $fixtureRoot "fixture-ca.pem"
        New-FixtureCertificate -Path $caPath

        $result = Invoke-FixtureBootstrap @("-SkipSync", "-ProductionCaPath", $caPath)

        $result.ExitCode | Should Not Be 0
    }

    It "拒绝多证书或伪造 PEM 内容" {
        $caPath = Join-Path $fixtureRoot "fixture-ca.pem"
        Set-Content -LiteralPath $caPath -Value "-----BEGIN CERTIFICATE-----`nONE`n-----END CERTIFICATE-----`n-----BEGIN CERTIFICATE-----`nTWO`n-----END CERTIFICATE-----" -Encoding ascii

        $result = Invoke-FixtureBootstrap @(
            "-SkipSync",
            "-ProductionCaPath", $caPath,
            "-ProductionHost", "192.168.192.159"
        )

        $result.ExitCode | Should Not Be 0
    }

    It "拒绝带 scheme、端口或 XML 字符的主机参数" {
        $caPath = Join-Path $fixtureRoot "fixture-ca.pem"
        New-FixtureCertificate -Path $caPath

        $result = Invoke-FixtureBootstrap @(
            "-SkipSync",
            "-ProductionCaPath", $caPath,
            "-ProductionHost", "https://nas.example.ts.net:5667"
        )

        $result.ExitCode | Should Not Be 0
    }

    It "拒绝单证书边界但非 X.509 的伪造 PEM" {
        $caPath = Join-Path $fixtureRoot "fixture-ca.pem"
        Set-Content -LiteralPath $caPath -Value "-----BEGIN CERTIFICATE-----`nNOT-A-CERTIFICATE`n-----END CERTIFICATE-----" -Encoding ascii

        $result = Invoke-FixtureBootstrap @(
            "-SkipSync",
            "-ProductionCaPath", $caPath,
            "-ProductionHost", "nas.example.ts.net"
        )

        $result.ExitCode | Should Not Be 0
    }

    It "拒绝把私钥和 CA 一起打入 APK" {
        $caPath = Join-Path $fixtureRoot "fixture-ca.pem"
        New-FixtureCertificate -Path $caPath
        Add-Content -LiteralPath $caPath -Value "-----BEGIN PRIVATE KEY-----`nPRIVATE-FIXTURE-ONLY`n-----END PRIVATE KEY-----" -Encoding ascii

        $result = Invoke-FixtureBootstrap @(
            "-SkipSync",
            "-ProductionCaPath", $caPath,
            "-ProductionHost", "nas.example.ts.net"
        )

        $result.ExitCode | Should Not Be 0
    }
}
