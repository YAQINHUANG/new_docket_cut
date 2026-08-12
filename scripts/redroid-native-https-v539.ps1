param(
    [string]$Serial = "192.168.192.159:5554",
    [switch]$KeepArtifacts,
    [switch]$RealisticPerformance,
    [int]$MediaCommandTimeoutSeconds = 300
)

$ErrorActionPreference = "Stop"
if ($MediaCommandTimeoutSeconds -lt 1 -or $MediaCommandTimeoutSeconds -gt 3600) {
    throw "MediaCommandTimeoutSeconds must be between 1 and 3600"
}
$utf8NoBom = [Text.UTF8Encoding]::new($false)
[Console]::OutputEncoding = $utf8NoBom
$OutputEncoding = $utf8NoBom
$repo = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$adb = "D:\Dev\Android\sdk\platform-tools\adb.exe"
$openssl = "D:\msys64\ucrt64\bin\openssl.exe"
$python = "C:\Users\huang\AppData\Local\hermes\hermes-agent\venv\Scripts\python.exe"
$ffmpeg = ""
$ffprobe = ""
$tempRoot = Join-Path ([IO.Path]::GetTempPath()) ("v539-native-https-" + [guid]::NewGuid().ToString("N"))
$dataDir = Join-Path $tempRoot "data"
$mediaDir = Join-Path $tempRoot "media"
$samplePath = Join-Path $mediaDir "v539-controlled.mp4"
$gallerySamplePath = Join-Path $mediaDir "v539-gallery-controlled.mp4"
$fixtureDurationSec = if ($RealisticPerformance) { 60 } else { 2 }
$fixtureWidth = if ($RealisticPerformance) { 1920 } else { 320 }
$fixtureHeight = if ($RealisticPerformance) { 1080 } else { 180 }
$fixturePreset = if ($RealisticPerformance) { "veryfast" } else { "ultrafast" }
$sampleName = Split-Path -Leaf $samplePath
$galleryName = "v539-gallery-" + [guid]::NewGuid().ToString("N") + ".mp4"
$projectName = "v539native-" + [guid]::NewGuid().ToString("N").Substring(0, 8)
$projectNamePattern = [regex]::Escape($projectName)
$remoteGalleryPath = "/sdcard/Movies/$galleryName"
$certPath = Join-Path $tempRoot "server.crt"
$keyPath = Join-Path $tempRoot "server.key"
$derPath = Join-Path $tempRoot "server.der"
$serverExe = Join-Path $tempRoot "server.exe"
$serverCfg = Join-Path $tempRoot "config.yaml"
$serverOut = Join-Path $tempRoot "server.stdout.log"
$serverErr = Join-Path $tempRoot "server.stderr.log"
$proxyOut = Join-Path $tempRoot "proxy.stdout.log"
$proxyErr = Join-Path $tempRoot "proxy.stderr.log"
$proxyRequestLog = Join-Path $tempRoot "proxy.requests.log"
$serverProcess = $null
$proxyProcess = $null
$nativePasswordFile = ""
$nativePasswordInputScript = ""
$remoteCert = ""
$certAdded = $false
$galleryPushed = $false
$redroidIdentityVerified = $false
$backendPort = 0
$proxyPort = 0
$reverseAdded = $false
$cleanupErrors = [System.Collections.Generic.List[string]]::new()
$cleanupStatus = [ordered]@{
    app_force_stop = $true
    app_clear = $true
    native_password_file = $true
    native_password_script = $true
    gallery_file = $true
    reverse = $true
    remote_cert = $true
    backend_process = $true
    proxy_process = $true
    temp_root = $true
}
$mainError = $null

function Record-CleanupError {
    param([Parameter(Mandatory)][string]$Name, [Parameter(Mandatory)][object]$ErrorRecord)
    $message = $ErrorRecord.Exception.Message
    $cleanupErrors.Add("$Name=$message")
    Write-Warning "HTTPS cleanup failed [$Name]: $message"
}

function Invoke-Adb {
    param([Parameter(Mandatory)][string[]]$Arguments)
    $output = & $adb -s $Serial @Arguments 2>&1
    if ($LASTEXITCODE -ne 0) {
        throw "adb failed: $($Arguments -join ' '): $($output -join ' ')"
    }
    return $output
}

function Get-UiXmlIfAvailable {
    param([Parameter(Mandatory)][string]$RemotePath)
    try {
        # 相册插件回收期间 UI dump 可能短暂返回非零；由外层有界轮询继续观察，不能把一次瞬态失败当成产品失败。
        Invoke-Adb @("shell", "uiautomator", "dump", $RemotePath) | Out-Null
        $xml = ((& $adb -s $Serial shell cat $RemotePath 2>$null) -join "")
        if ([string]::IsNullOrWhiteSpace($xml)) { return "" }
        return $xml
    } catch {
        return ""
    }
}

function Assert-DevicePathAbsent {
    param([Parameter(Mandatory)][string]$RemotePath)
    [void](Invoke-Adb @("shell", "test", "!", "-e", $RemotePath))
}

function Invoke-MediaCommand {
    param(
        [Parameter(Mandatory)][string]$FilePath,
        [Parameter(Mandatory)][string[]]$Arguments,
        [int]$TimeoutSec = $MediaCommandTimeoutSeconds
    )
    $startInfo = [System.Diagnostics.ProcessStartInfo]::new()
    $startInfo.FileName = $FilePath
    $startInfo.WorkingDirectory = $repo
    $startInfo.UseShellExecute = $false
    $startInfo.RedirectStandardOutput = $true
    $startInfo.RedirectStandardError = $true
    foreach ($argument in $Arguments) {
        [void]$startInfo.ArgumentList.Add([string]$argument)
    }
    $process = [System.Diagnostics.Process]::new()
    $process.StartInfo = $startInfo
    try {
        if (-not $process.Start()) {
            throw "failed to start media command $FilePath"
        }
        $stdoutTask = $process.StandardOutput.ReadToEndAsync()
        $stderrTask = $process.StandardError.ReadToEndAsync()
        $timedOut = -not $process.WaitForExit($TimeoutSec * 1000)
        if ($timedOut) {
            try { $process.Kill($true) } catch {}
            [void]$process.WaitForExit(5000)
            try { [void]$stdoutTask.Wait(5000) } catch {}
            try { [void]$stderrTask.Wait(5000) } catch {}
            $timeoutOutput = @("media command timed out after ${TimeoutSec}s: $FilePath")
            if ($stdoutTask.IsCompleted) {
                try { $timeoutOutput += @($stdoutTask.GetAwaiter().GetResult() -split "`r?`n") } catch {}
            }
            if ($stderrTask.IsCompleted) {
                try { $timeoutOutput += @($stderrTask.GetAwaiter().GetResult() -split "`r?`n") } catch {}
            }
            return [pscustomobject]@{
                Output = @($timeoutOutput | Where-Object { -not [string]::IsNullOrWhiteSpace($_) })
                ExitCode = -1
                TimedOut = $timedOut
            }
        }
        $timedOut = $false
        $stdout = $stdoutTask.GetAwaiter().GetResult()
        $stderr = $stderrTask.GetAwaiter().GetResult()
        $output = @(
            ($stdout -split "`r?`n")
            ($stderr -split "`r?`n")
        ) | Where-Object { -not [string]::IsNullOrWhiteSpace($_) }
        return [pscustomobject]@{
            Output = @($output)
            ExitCode = $process.ExitCode
            TimedOut = $timedOut
        }
    } finally {
        $process.Dispose()
    }
}

function Get-FrameSampleSeconds {
    param(
        [Parameter(Mandatory)][double]$DurationSec,
        [int]$Count = 100,
        [double]$SafetyWindowRatio = 0.75
    )
    if ([double]::IsNaN($DurationSec) -or [double]::IsInfinity($DurationSec) -or $DurationSec -le 0) {
        throw "controlled frame benchmark duration must be finite and positive"
    }
    if ($Count -lt 1) { throw "controlled frame benchmark sample count must be positive" }
    if ([double]::IsNaN($SafetyWindowRatio) -or [double]::IsInfinity($SafetyWindowRatio) -or $SafetyWindowRatio -le 0 -or $SafetyWindowRatio -ge 1) {
        throw "controlled frame benchmark safety window ratio must be between 0 and 1"
    }

    $windowSec = $DurationSec * $SafetyWindowRatio
    if ([double]::IsNaN($windowSec) -or [double]::IsInfinity($windowSec) -or $windowSec -le 0 -or $windowSec -ge $DurationSec) {
        throw "controlled frame benchmark duration window is outside the source"
    }
    $sampleTexts = [System.Collections.Generic.List[string]]::new()
    $previousSec = 0.0
    for ($sampleIndex = 0; $sampleIndex -lt $Count; $sampleIndex++) {
        $sampleSec = (($sampleIndex + 0.5) * $windowSec) / $Count
        if ([double]::IsNaN($sampleSec) -or [double]::IsInfinity($sampleSec) -or $sampleSec -le 0 -or $sampleSec -ge $DurationSec) {
            throw "controlled frame benchmark sample timestamp is outside the source"
        }
        $sampleText = $sampleSec.ToString('0.####################', [Globalization.CultureInfo]::InvariantCulture)
        $parsedSec = [double]::Parse($sampleText, [Globalization.CultureInfo]::InvariantCulture)
        if ([double]::IsNaN($parsedSec) -or [double]::IsInfinity($parsedSec) -or $parsedSec -le $previousSec -or $parsedSec -ge $DurationSec) {
            throw "frame sample timestamp is not strictly increasing"
        }
        [void]$sampleTexts.Add($sampleText)
        $previousSec = $parsedSec
    }
    return [pscustomobject]@{
        WindowSec = $windowSec
        SampleTexts = $sampleTexts
        SampleCount = $sampleTexts.Count
    }
}

function Get-PercentileValue {
    # P-03 分位数采用 linear interpolation，与 bench-midframe.go 保持一致。
    param(
        [Parameter(Mandatory)][int64[]]$SortedValues,
        [Parameter(Mandatory)][double]$Percentile
    )
    if ($SortedValues.Count -eq 0) { throw "cannot calculate percentile for an empty sample set" }
    if ([double]::IsNaN($Percentile) -or [double]::IsInfinity($Percentile) -or $Percentile -lt 0 -or $Percentile -gt 1) {
        throw "percentile must be between 0 and 1"
    }
    $index = $Percentile * ($SortedValues.Count - 1)
    $lowIndex = [int][Math]::Floor($index)
    $highIndex = [int][Math]::Ceiling($index)
    if ($lowIndex -eq $highIndex) { return [int64]$SortedValues[$lowIndex] }
    $fraction = $index - $lowIndex
    $interpolated = [double]$SortedValues[$lowIndex] + $fraction * ([double]$SortedValues[$highIndex] - [double]$SortedValues[$lowIndex])
    return [int64][Math]::Truncate($interpolated)
}

function Write-DeviceFile {
    param(
        [Parameter(Mandatory)][string]$RemotePath,
        [Parameter(Mandatory)][string]$Content
    )
    $output = $Content | & $adb -s $Serial shell sh -c "cat > $RemotePath" 2>&1
    if ($LASTEXITCODE -ne 0) {
        throw "adb device file write failed: $RemotePath ($($output -join ' '))"
    }
}

function Get-RedroidIdentity {
    $hardware = ((Invoke-Adb @("shell", "getprop", "ro.hardware")) -join "").Trim()
    $fingerprint = ((Invoke-Adb @("shell", "getprop", "ro.build.fingerprint")) -join "").Trim()
    $flavor = ((Invoke-Adb @("shell", "getprop", "ro.build.flavor")) -join "").Trim()
    return [pscustomobject]@{
        Hardware = $hardware
        Fingerprint = $fingerprint
        Flavor = $flavor
    }
}

function Ensure-RedroidAdbRoot {
    $currentId = ((Invoke-Adb @("shell", "id")) -join "").Trim()
    if ($currentId -match 'uid=0\(root\)') {
        Write-Output "redroid_adb_root=True"
        return
    }

    $rootOutput = & $adb -s $Serial root 2>&1
    if ($LASTEXITCODE -ne 0) {
        throw "adb root failed: $($rootOutput -join ' ')"
    }

    $rootId = ""
    for ($attempt = 0; $attempt -lt 10; $attempt++) {
        Start-Sleep -Milliseconds 500
        $rootIdOutput = & $adb -s $Serial shell id 2>&1
        if ($LASTEXITCODE -eq 0) {
            $rootId = ($rootIdOutput -join "").Trim()
            if ($rootId -match 'uid=0\(root\)') {
                Write-Output "redroid_adb_root=True"
                return
            }
        }
    }
    throw "adb root did not produce a root shell: $rootId"
}

function Wait-TcpPort {
    param([int]$Port, [int]$Attempts = 30)
    for ($i = 0; $i -lt $Attempts; $i++) {
        $client = [Net.Sockets.TcpClient]::new()
        try {
            $task = $client.ConnectAsync("127.0.0.1", $Port)
            if ($task.Wait(500) -and $client.Connected) { return $true }
        }
        finally { $client.Dispose() }
        Start-Sleep -Milliseconds 100
    }
    return $false
}

function Get-FreeTcpPort {
    $listener = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback, 0)
    try {
        $listener.Start()
        return ([Net.IPEndPoint]$listener.LocalEndpoint).Port
    }
    finally { $listener.Stop() }
}

function Invoke-ControlledJson {
    param(
        [Parameter(Mandatory)][string]$ApiBase,
        [Parameter(Mandatory)][string]$Path,
        [ValidateSet("GET", "POST", "PUT", "PATCH", "DELETE")][string]$Method = "GET",
        [object]$Body,
        [Parameter(Mandatory)][Microsoft.PowerShell.Commands.WebRequestSession]$Session
    )
    $request = @{
        Uri = "$ApiBase$Path"
        Method = $Method
        UseBasicParsing = $true
        TimeoutSec = 30
        SkipCertificateCheck = $true
        SkipHttpErrorCheck = $true
        WebSession = $Session
        Headers = @{ Origin = "https://localhost" }
    }
    if ($null -ne $Body) {
        $request.ContentType = "application/json"
        $request.Body = $Body | ConvertTo-Json -Compress -Depth 10
    }
    try {
        $response = Invoke-WebRequest @request
    }
    catch {
        throw "controlled API request failed [$Method $Path]: $($_.Exception.Message)"
    }
    $json = $null
    if (-not [string]::IsNullOrWhiteSpace($response.Content)) {
        try { $json = $response.Content | ConvertFrom-Json }
        catch { throw "controlled API returned invalid JSON [$Method $Path]" }
    }
    return [pscustomobject]@{
        StatusCode = [int]$response.StatusCode
        Json = $json
        Content = $response.Content
    }
}

function Invoke-ControlledBinary {
    param(
        [Parameter(Mandatory)][string]$ApiBase,
        [Parameter(Mandatory)][string]$Path,
        [Parameter(Mandatory)][Microsoft.PowerShell.Commands.WebRequestSession]$Session
    )
    $request = @{
        Uri = "$ApiBase$Path"
        Method = "GET"
        UseBasicParsing = $true
        TimeoutSec = 30
        SkipCertificateCheck = $true
        SkipHttpErrorCheck = $true
        WebSession = $Session
        Headers = @{ Origin = "https://localhost" }
    }
    try {
        $response = Invoke-WebRequest @request
    }
    catch {
        throw "controlled binary request failed [GET $Path]: $($_.Exception.Message)"
    }
    $contentType = [string]$response.Headers["Content-Type"]
    if ($contentType -notmatch '(?i)^image/') {
        throw "controlled binary response content type was not an image [$Path]: $contentType"
    }
    $bodyLength = 0L
    if ($null -ne $response.RawContentStream) {
        try { $bodyLength = [int64]$response.RawContentStream.Length } catch { $bodyLength = 0L }
    }
    if ($bodyLength -le 0 -and -not [string]::IsNullOrEmpty([string]$response.Content)) {
        $bodyLength = [Text.Encoding]::UTF8.GetByteCount([string]$response.Content)
    }
    if ($bodyLength -le 0) { throw "controlled binary response body was empty [$Path]" }
    return $response
}

function Assert-ControlledStatus {
    param(
        [Parameter(Mandatory)][object]$Response,
        [Parameter(Mandatory)][int[]]$Expected,
        [Parameter(Mandatory)][string]$Operation
    )
    if ($Expected -notcontains [int]$Response.StatusCode) {
        $detail = if ($Response.Content) { $Response.Content } else { "<empty>" }
        throw "$Operation unexpected HTTP status $($Response.StatusCode): $detail"
    }
}

function Get-ProjectCreateRequestCount {
    return @(Get-ProjectCreateRequestRecords).Count
}

function Get-ProjectCreateRequestRecords {
    if (-not [IO.File]::Exists($proxyRequestLog)) { return @() }
    return @(
        Get-Content -LiteralPath $proxyRequestLog |
            Where-Object { $_ -match '^POST /api/projects -> \d{3}$' }
    )
}

function Get-RedactedUiExcerpt {
    param(
        [Parameter(Mandatory)][string]$Ui,
        [Parameter(Mandatory)][string]$Pattern,
        [int]$MaxNodes = 30
    )
    return (($Ui -split '><' |
            Where-Object { $_ -match $Pattern } |
            ForEach-Object {
                if ($_ -match 'class="android\.widget\.EditText"') {
                    $_ -replace 'text="[^"]*"', 'text="[REDACTED]"'
                }
                else { $_ }
            } |
            Select-Object -First $MaxNodes) -join ' | ')
}

function Wait-RedroidLoginForm {
    param(
        [int]$Attempts = 12,
        [int]$DelayMs = 500
    )
    $lastDumpState = "native_login_form_dump_exit=unknown"
    for ($attempt = 0; $attempt -lt $Attempts; $attempt++) {
        try {
            $dumpOutput = & $adb -s $Serial shell uiautomator dump /sdcard/v539_native_login_form.xml 2>&1
            $dumpExit = $LASTEXITCODE
            if ($dumpExit -ne 0) {
                $lastDumpState = "native_login_form_dump_exit=$dumpExit attempt=$attempt error=$($dumpOutput -join ' ')"
                Start-Sleep -Milliseconds $DelayMs
                continue
            }
            $ui = ((& $adb -s $Serial shell cat /sdcard/v539_native_login_form.xml 2>$null) -join "")
            $lastDumpState = "native_login_form_dump_exit=0 attempt=$attempt ui_length=$($ui.Length)"
            $edits = [regex]::Matches($ui, 'class="android\.widget\.EditText"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"')
            # 以两个输入框和下半屏按钮判断，避免 XML 中文 text 在不同 Android 版本被转义/缺失，
            # 同时排除右上角“设置”按钮。
            $login = $null
            foreach ($button in [regex]::Matches($ui, 'class="android\.widget\.Button"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"')) {
                $top = [int]$button.Groups[2].Value
                if ($top -ge 250) {
                    $login = $button
                    break
                }
            }
            $buttonCount = @([regex]::Matches($ui, 'class="android\.widget\.Button"')).Count
            $lastDumpState = "$lastDumpState edits=$($edits.Count) buttons=$buttonCount"
            if ($edits.Count -eq 2 -and $null -ne $login) {
                $script:lastLoginFormDumpState = $lastDumpState
                return [pscustomobject]@{
                    Ui = $ui
                    EditMatches = $edits
                    LoginButtonMatch = $login
                }
            }
        }
        catch {
            $lastDumpState = "native_login_form_dump_exit=exception attempt=$attempt error=$($_.Exception.Message)"
        }
        Start-Sleep -Milliseconds $DelayMs
    }
    throw "native login form controls were not discovered ($lastDumpState)"
}

function Build-CurrentApk {
    $webDir = Join-Path $repo "web"
    $capCli = Join-Path $repo "node_modules/.bin/cap.cmd"
    $androidBootstrap = Join-Path $repo "scripts/bootstrap-android-v539.ps1"
    $gradle = Join-Path $repo "android/gradlew.bat"
    $apk = Join-Path $repo "android/app/build/outputs/apk/debug/app-debug.apk"
    if (-not (Test-Path -LiteralPath $capCli -PathType Leaf)) { throw "Capacitor CLI not found" }
    if (-not (Test-Path -LiteralPath $androidBootstrap -PathType Leaf)) { throw "Android bootstrap script missing" }
    $javaHome = $env:V539_JAVA_HOME
    if ([string]::IsNullOrWhiteSpace($javaHome)) { $javaHome = $env:JAVA_HOME }
    if ([string]::IsNullOrWhiteSpace($javaHome) -or -not (Test-Path -LiteralPath (Join-Path $javaHome "bin/java.exe"))) {
        throw "Java 21+ is required for current APK build"
    }
    $oldJavaHome = $env:JAVA_HOME
    $oldAndroidHome = $env:ANDROID_HOME
    $oldAndroidSdkRoot = $env:ANDROID_SDK_ROOT
    try {
        $env:JAVA_HOME = $javaHome
        $sdk = $env:V539_ANDROID_SDK
        if ([string]::IsNullOrWhiteSpace($sdk)) { $sdk = $env:ANDROID_HOME }
        if ([string]::IsNullOrWhiteSpace($sdk)) { $sdk = $env:ANDROID_SDK_ROOT }
        if ([string]::IsNullOrWhiteSpace($sdk) -or -not (Test-Path -LiteralPath $sdk)) { throw "Android SDK is required for current APK build" }
        $env:ANDROID_HOME = $sdk
        $env:ANDROID_SDK_ROOT = $sdk
        Push-Location -LiteralPath $webDir
        try {
            & npm.cmd run build *> $null
            if ($LASTEXITCODE -ne 0) { throw "current web build failed" }
        }
        finally { Pop-Location }
        Push-Location -LiteralPath $repo
        try {
            $pwsh = (Get-Command pwsh -ErrorAction SilentlyContinue).Source
            if ([string]::IsNullOrWhiteSpace($pwsh)) { $pwsh = (Get-Command powershell -ErrorAction Stop).Source }
            & $pwsh -NoProfile -File $androidBootstrap -SkipSync *> $null
            if ($LASTEXITCODE -ne 0) { throw "Android security bootstrap failed" }
            if (-not (Test-Path -LiteralPath $gradle -PathType Leaf)) { throw "Android Gradle wrapper not found after bootstrap" }
            & $capCli sync android *> $null
            if ($LASTEXITCODE -ne 0) { throw "Capacitor sync failed" }
            $pluginManifest = Join-Path $repo "android/app/src/main/assets/capacitor.plugins.json"
            if (-not (Test-Path -LiteralPath $pluginManifest -PathType Leaf)) {
                throw "Capacitor plugin manifest missing after sync"
            }
            $pluginEntries = @(Get-Content -LiteralPath $pluginManifest -Raw | ConvertFrom-Json)
            $cameraEntries = @($pluginEntries | Where-Object { $_.pkg -eq "@capacitor/camera" -and $_.classpath -eq "com.capacitorjs.plugins.camera.CameraPlugin" })
            if ($cameraEntries.Count -ne 1) {
                throw "Capacitor camera plugin was not registered after sync"
            }
        }
        finally { Pop-Location }
        Push-Location -LiteralPath (Join-Path $repo "android")
        try {
            & $gradle assembleDebug --no-daemon --rerun-tasks *> $null
            if ($LASTEXITCODE -ne 0) { throw "current APK build failed" }
        }
        finally { Pop-Location }
    }
    finally {
        $env:JAVA_HOME = $oldJavaHome
        $env:ANDROID_HOME = $oldAndroidHome
        $env:ANDROID_SDK_ROOT = $oldAndroidSdkRoot
    }
    if (-not (Test-Path -LiteralPath $apk -PathType Leaf)) { throw "APK output missing" }
    return $apk
}

try {
    if ($Serial -notmatch ":5554$") { throw "Serial must use the redroid 5554 endpoint" }
    if (-not (Test-Path -LiteralPath $adb -PathType Leaf)) { throw "adb not found" }
    if (-not (Test-Path -LiteralPath $openssl -PathType Leaf)) { throw "openssl not found" }
    if (-not (Test-Path -LiteralPath $python -PathType Leaf)) { throw "python not found" }
    $redroidIdentity = Get-RedroidIdentity
    $redroidIdentityMatches = $redroidIdentity.Hardware -match '(?i)^redroid($|_)' -and
        $redroidIdentity.Fingerprint -match '(?i)(^|/)redroid(_|/)' -and
        $redroidIdentity.Flavor -match '(?i)^redroid'
    Write-Output "redroid_identity_verified=$redroidIdentityMatches"
    Write-Output "redroid_identity_hardware=$($redroidIdentity.Hardware)"
    Write-Output "redroid_identity_flavor=$($redroidIdentity.Flavor)"
    if (-not $redroidIdentityMatches) {
        foreach ($key in @("app_force_stop", "app_clear", "gallery_file", "reverse", "remote_cert", "backend_process", "proxy_process")) {
            $cleanupStatus[$key] = "skipped_identity"
        }
        throw "target is not the expected redroid instance; destructive reset refused"
    }
    $redroidIdentityVerified = $true
    Ensure-RedroidAdbRoot
    $ffmpegCommand = Get-Command ffmpeg -ErrorAction SilentlyContinue
    $ffprobeCommand = Get-Command ffprobe -ErrorAction SilentlyContinue
    if ($null -eq $ffmpegCommand -or $null -eq $ffprobeCommand) { throw "ffmpeg and ffprobe are required" }
    $ffmpeg = $ffmpegCommand.Source
    $ffprobe = $ffprobeCommand.Source
    New-Item -ItemType Directory -Path $dataDir, $mediaDir -Force | Out-Null
    $backendPort = Get-FreeTcpPort
    do { $proxyPort = Get-FreeTcpPort } while ($proxyPort -eq $backendPort)
    Write-Output "controlled_backend_port=$backendPort"
    Write-Output "controlled_proxy_port=$proxyPort"
    Write-Output "media_command_timeout_seconds=$MediaCommandTimeoutSeconds"

    # 受控素材只写入本次随机临时目录，不触碰仓库或真实 NAS。
    $fixtureMedia = Invoke-MediaCommand -FilePath $ffmpeg -Arguments @(
        "-y", "-hide_banner", "-loglevel", "error",
        "-f", "lavfi", "-i", "testsrc2=size=${fixtureWidth}x${fixtureHeight}:rate=30:duration=$fixtureDurationSec",
        "-f", "lavfi", "-i", "sine=frequency=1000:sample_rate=44100:duration=$fixtureDurationSec",
        "-t", "$fixtureDurationSec", "-c:v", "libx264", "-preset", $fixturePreset,
        "-pix_fmt", "yuv420p", "-c:a", "aac", "-movflags", "+faststart", "-shortest", $samplePath
    )
    if ($fixtureMedia.TimedOut -or $fixtureMedia.ExitCode -ne 0 -or -not (Test-Path -LiteralPath $samplePath -PathType Leaf)) {
        throw "controlled media generation failed: $($fixtureMedia.Output -join ' ')"
    }
    $sampleInfo = Get-Item -LiteralPath $samplePath
    if ($sampleInfo.Length -le 0) { throw "controlled media generation produced an empty file" }
    $fixtureProbeResult = Invoke-MediaCommand -FilePath $ffprobe -Arguments @(
        "-v", "error", "-select_streams", "v:0",
        "-show_entries", "stream=codec_name,width,height,avg_frame_rate",
        "-show_entries", "format=duration", "-of", "json", $samplePath
    )
    $fixtureProbeLines = @($fixtureProbeResult.Output)
    if ($fixtureProbeResult.TimedOut -or $fixtureProbeResult.ExitCode -ne 0) { throw "controlled media ffprobe failed: $($fixtureProbeLines -join ' ')" }
    try { $fixtureProbe = ($fixtureProbeLines -join "`n") | ConvertFrom-Json } catch { throw "controlled media ffprobe JSON was invalid" }
    $fixtureStream = @($fixtureProbe.streams | Select-Object -First 1)
    if ($fixtureStream.Count -ne 1) { throw "controlled media ffprobe returned no video stream" }
    if ([string]$fixtureStream[0].codec_name -ne "h264") { throw "controlled media ffprobe codec did not match libx264 output" }
    $fixtureProbeFpsParts = ([string]$fixtureStream[0].avg_frame_rate) -split '/'
    if ($fixtureProbeFpsParts.Count -ne 2 -or [double]$fixtureProbeFpsParts[1] -eq 0) { throw "controlled media ffprobe frame rate was invalid" }
    $fixtureProbeFps = [double]$fixtureProbeFpsParts[0] / [double]$fixtureProbeFpsParts[1]
    $fixtureProbeDuration = [double]::Parse([string]$fixtureProbe.format.duration, [Globalization.CultureInfo]::InvariantCulture)
    if ([int]$fixtureStream[0].width -ne $fixtureWidth -or [int]$fixtureStream[0].height -ne $fixtureHeight -or [Math]::Abs($fixtureProbeFps - 30) -gt 0.01 -or [Math]::Abs($fixtureProbeDuration - $fixtureDurationSec) -gt 0.25) {
        throw "controlled media ffprobe metadata did not match the selected fixture profile"
    }
    Write-Output "controlled_media_generated=True"
    Write-Output "controlled_media_bytes=$($sampleInfo.Length)"
    Write-Output "redroid_performance_evidence=CONTROLLED_HTTPS_REDROID_SUBSTITUTE"
    Write-Output "redroid_fixture_source=synthetic_testsrc2_sine"
    Write-Output "redroid_p03_profile=$(if ($RealisticPerformance) { 'realistic' } else { 'short' })"
    Write-Output "redroid_p03_fixture_duration_sec=$fixtureDurationSec"
    Write-Output "redroid_p03_fixture_width=$fixtureWidth"
    Write-Output "redroid_p03_fixture_height=$fixtureHeight"
    Write-Output "redroid_p03_fixture_fps=30"
    Write-Output "redroid_p03_fixture_codec=libx264"
    Write-Output "redroid_p03_fixture_probe_codec=$($fixtureStream[0].codec_name)"
    Write-Output "redroid_p03_fixture_probe_width=$($fixtureStream[0].width)"
    Write-Output "redroid_p03_fixture_probe_height=$($fixtureStream[0].height)"
    Write-Output "redroid_p03_fixture_probe_fps=$($fixtureProbeFps.ToString('0.###', [Globalization.CultureInfo]::InvariantCulture))"
    Write-Output "redroid_p03_fixture_probe_duration_sec=$($fixtureProbeDuration.ToString('0.###', [Globalization.CultureInfo]::InvariantCulture))"

    # 相册链路使用不同音调的受控短视频，避免与后续主机导入素材触发 QuickHash 去重。
    $galleryMedia = Invoke-MediaCommand -FilePath $ffmpeg -Arguments @(
        "-y", "-hide_banner", "-loglevel", "error",
        "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=30:duration=2",
        "-f", "lavfi", "-i", "sine=frequency=880:sample_rate=44100:duration=2",
        "-t", "2", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
        "-c:a", "aac", "-movflags", "+faststart", "-shortest", $gallerySamplePath
    )
    if ($galleryMedia.TimedOut -or $galleryMedia.ExitCode -ne 0 -or -not (Test-Path -LiteralPath $gallerySamplePath -PathType Leaf)) {
        throw "controlled gallery media generation failed: $($galleryMedia.Output -join ' ')"
    }
    $gallerySampleInfo = Get-Item -LiteralPath $gallerySamplePath
    if ($gallerySampleInfo.Length -le 0) { throw "controlled gallery media generation produced an empty file" }
    $gallerySampleHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $gallerySamplePath).Hash
    Write-Output "controlled_gallery_media_generated=True"
    Write-Output "controlled_gallery_media_bytes=$($gallerySampleInfo.Length)"

    # 将不同于主机导入的受控短视频放入 5554 的媒体目录，供 Capacitor Camera.chooseFromGallery 触发真实系统选择器。
    Invoke-Adb @("shell", "mkdir", "-p", "/sdcard/Movies") | Out-Null
    # push 可能在传输末段断链但已写入部分文件；先登记路径，finally 才能兜底删除。
    $galleryPushed = $true
    $galleryPush = & $adb -s $Serial push $gallerySamplePath $remoteGalleryPath 2>&1
    if ($LASTEXITCODE -ne 0) { throw "adb gallery media push failed: $($galleryPush -join ' ')" }
    # push 成功即已在设备上留下文件；即使后续媒体扫描失败，finally 也必须尝试删除。
    $galleryPushed = $true
    Invoke-Adb @("shell", "am", "broadcast", "-a", "android.intent.action.MEDIA_SCANNER_SCAN_FILE", "-d", "file://$remoteGalleryPath") | Out-Null
    Start-Sleep -Seconds 2
    Write-Output "native_gallery_media_pushed=True"
    Write-Output "native_gallery_media_name=$galleryName"

    # 验收必须从当前源码重建，禁止复用未知来源的旧 APK。
    $apk = Build-CurrentApk
    if (-not (Test-Path -LiteralPath $apk -PathType Leaf)) { throw "APK output missing" }
    $apkHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $apk).Hash
    $install = Invoke-Adb @("install", "-r", $apk)
    Write-Output "current_apk_installed=True"
    Write-Output "current_apk_sha256=$apkHash"

    # 仅为 debug redroid 生成一天有效期的 localhost 证书；subject 每轮唯一，避免上次异常遗留的 subject hash 阻断本轮。
    $certSubject = "localhost-v539-$([guid]::NewGuid().ToString('N'))"
    & $openssl req -x509 -newkey rsa:2048 -nodes -sha256 -days 1 -keyout $keyPath -out $certPath -subj "/CN=$certSubject" -addext "subjectAltName=DNS:localhost,IP:127.0.0.1" 2>$null | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "openssl certificate generation failed" }
    & $openssl x509 -in $certPath -outform DER -out $derPath 2>$null | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "openssl DER conversion failed" }
    $certHash = ((& $openssl x509 -in $certPath -subject_hash_old -noout 2>$null | Select-Object -First 1).Trim())
    if ($certHash -notmatch "^[0-9a-f]+$") { throw "certificate subject hash unavailable" }
    $remoteCert = "/data/misc/user/0/cacerts-added/$certHash.0"
    Invoke-Adb @("shell", "mkdir", "-p", "/data/misc/user/0/cacerts-added") | Out-Null
    $remoteCertProbe = & $adb -s $Serial @("shell", "test", "-e", $remoteCert) 2>&1
    if ($LASTEXITCODE -eq 0) { throw "remote certificate path is already occupied: $remoteCert" }
    if ($LASTEXITCODE -ne 1) { throw "remote certificate collision probe failed: $remoteCert ($($remoteCertProbe -join ' '))" }
    # push 可能在传输末段断链但已写入部分证书；先登记路径，finally 兜底删除。
    $certAdded = $true
    $push = & $adb -s $Serial push $derPath $remoteCert 2>&1
    if ($LASTEXITCODE -ne 0) { throw "adb certificate push failed: $($push -join ' ')" }
    # push 成功即已在设备上留下远端文件；即使后续 chmod 失败，finally 也必须尝试删除。
    Invoke-Adb @("shell", "chmod", "644", $remoteCert) | Out-Null

    $configText = Get-Content -LiteralPath (Join-Path $repo "config.yaml") -Raw
    $hashMatch = [regex]::Match($configText, 'password_hash:\s*"([^"]+)"')
    if (-not $hashMatch.Success) { throw "password hash missing from config.yaml" }
    $dataYaml = $dataDir.Replace("\", "/").Replace("'", "''")
    $mediaYaml = $mediaDir.Replace("\", "/").Replace("'", "''")
    $runtime = @"
server:
  addr: "127.0.0.1:$backendPort"
  data_dir: '$dataYaml'
  media_roots:
    - '$mediaYaml'
  cors_allowed_origins:
    - "https://localhost"
  storage_quota_gb: 0
  min_free_gb: 0
  cleanup_threshold_gb: 0
  disk_alert_threshold_gb: 0
auth:
  username: "admin"
  password_hash: "$($hashMatch.Groups[1].Value)"
  cookie_samesite: "none"
ffmpeg:
  bin: "ffmpeg"
  ffprobe: "ffprobe"
  vcodec: "libx264"
project:
  default_fps: 30
llm:
  provider: ""
  api_key: ""
  endpoint: ""
  model: ""
"@
    Set-Content -LiteralPath $serverCfg -Value $runtime -Encoding utf8
    & go build -o $serverExe .\cmd\server
    if ($LASTEXITCODE -ne 0) { throw "controlled HTTPS backend build failed" }
    $serverProcess = Start-Process -FilePath $serverExe -WorkingDirectory $repo -Environment @{ CONFIG = $serverCfg } -RedirectStandardOutput $serverOut -RedirectStandardError $serverErr -WindowStyle Hidden -PassThru
    $healthReady = $false
    for ($i = 0; $i -lt 60; $i++) {
        if ($serverProcess.HasExited) { throw "controlled HTTPS backend exited before health" }
        try {
            $health = Invoke-WebRequest -UseBasicParsing -Uri "http://127.0.0.1:$backendPort/health" -TimeoutSec 1
            if ($health.StatusCode -eq 200) { $healthReady = $true; break }
        }
        catch { }
        Start-Sleep -Milliseconds 250
    }
    if (-not $healthReady) { throw "controlled HTTPS backend health timeout" }

    # Python 标准库反向代理，只转发本次 redroid 调试所需的 HTTP API。
    $proxySource = @'
import http.client
import http.server
import json
import ssl

class Proxy(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    def forward(self):
        length = int(self.headers.get("Content-Length", "0") or "0")
        body = self.rfile.read(length) if length else None
        headers = {k: v for k, v in self.headers.items()
                   if k.lower() not in ("host", "connection", "content-length")}
        conn = http.client.HTTPConnection("127.0.0.1", /BACKEND_PORT/, timeout=30)
        try:
            conn.request(self.command, self.path, body=body, headers=headers)
            response = conn.getresponse()
            data = response.read()
            self.send_response(response.status, response.reason)
            for key, value in response.getheaders():
                if key.lower() in ("connection", "transfer-encoding", "content-length"):
                    continue
                self.send_header(key, value)
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
            with open("/REQUEST_LOG_PATH/", "a", encoding="utf-8") as log:
                 log.write(f"{self.command} {self.path} -> {response.status}\n")
                 if self.path == "/api/login" and body:
                     try:
                         login = json.loads(body.decode("utf-8"))
                         log.write(f"login_body username_len={len(str(login.get('username', '')))} password_len={len(str(login.get('password', '')))}\n")
                     except Exception:
                         log.write("login_body parse_error=True\n")
        finally:
            conn.close()
    do_GET = forward
    do_POST = forward
    do_PUT = forward
    do_DELETE = forward
    do_OPTIONS = forward
    def log_message(self, fmt, *args):
        pass

context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
context.load_cert_chain("/CERT_PATH/", "/KEY_PATH/")
server = http.server.ThreadingHTTPServer(("127.0.0.1", /PROXY_PORT/), Proxy)
server.socket = context.wrap_socket(server.socket, server_side=True)
server.serve_forever()
'@
    $proxySource = $proxySource.Replace("/CERT_PATH/", $certPath.Replace("\", "/")).Replace("/KEY_PATH/", $keyPath.Replace("\", "/")).Replace("/REQUEST_LOG_PATH/", $proxyRequestLog.Replace("\", "/")).Replace("/BACKEND_PORT/", $backendPort.ToString()).Replace("/PROXY_PORT/", $proxyPort.ToString())
    $proxyB64 = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($proxySource))
    $proxyArg = "import base64;exec(base64.b64decode('$proxyB64'))"
    # Start-Process 在 Windows 上会重新解析含空格的参数，显式包裹 -c 代码避免只传入 "import"。
    $proxyCommand = '-c "' + $proxyArg.Replace('"', '\"') + '"'
    $proxyProcess = Start-Process -FilePath $python -ArgumentList $proxyCommand -WorkingDirectory $repo -RedirectStandardOutput $proxyOut -RedirectStandardError $proxyErr -WindowStyle Hidden -PassThru
    if (-not (Wait-TcpPort -Port $proxyPort)) { throw "HTTPS proxy listen timeout" }
    $proxyHealth = Invoke-WebRequest -Uri "https://127.0.0.1:$proxyPort/health" -SkipCertificateCheck -UseBasicParsing
    Write-Output "host_https_proxy_health=$($proxyHealth.StatusCode)"
    Write-Output "host_https_proxy_request_logged=$([IO.File]::Exists($proxyRequestLog))"

    # 不覆盖调用方已有的 tcp:443 reverse，避免 finally 误删用户映射。
    $reverseList = @(Invoke-Adb @("reverse", "--list"))
    if ($reverseList | Where-Object { $_ -match '(^|\s)tcp:443\s' }) {
        throw "adb reverse tcp:443 is already in use; refusing to overwrite an existing mapping"
    }
    Invoke-Adb @("reverse", "tcp:443", "tcp:$proxyPort") | Out-Null
    $reverseAdded = $true
    # 关闭验收脚本可能遗留的浏览器，确保后续 UI 证据确实来自原生包。
    Invoke-Adb @("shell", "am", "force-stop", "com.mmbox.xbrowser.pro") | Out-Null
    Invoke-Adb @("shell", "am", "force-stop", "org.mozilla.firefox") | Out-Null
    Invoke-Adb @("shell", "am", "force-stop", "com.anydesk.anydeskandroid") | Out-Null
    Invoke-Adb @("shell", "am", "force-stop", "com.newdocketcut.app") | Out-Null
    Invoke-Adb @("shell", "pm", "clear", "com.newdocketcut.app") | Out-Null
    Invoke-Adb @("shell", "ime", "set", "com.android.inputmethod.latin/.LatinIME") | Out-Null
    Invoke-Adb @("shell", "am", "start", "-S", "-W", "-n", "com.newdocketcut.app/.MainActivity") | Out-Null
    Start-Sleep -Seconds 3
    Invoke-Adb @("shell", "uiautomator", "dump", "/sdcard/v539_native_initial.xml") | Out-Null
    $initialUi = ((& $adb -s $Serial shell cat /sdcard/v539_native_initial.xml 2>$null) -join "")
    Write-Output "native_initial_ui_excerpt=$(($initialUi -split '><' | Where-Object { $_ -match '登录|后端|用户名|密码|保存|清除|https|设置' } | Select-Object -First 20) -join ' | ')"
    Invoke-Adb @("shell", "screencap", "-p", "/sdcard/v539_native_initial.png") | Out-Null
    & $adb -s $Serial pull /sdcard/v539_native_initial.png (Join-Path $tempRoot "native_initial.png") 2>&1 | Out-Null
    $topBefore = Invoke-Adb @("shell", "dumpsys", "activity", "activities")
    $topBeforeLine = $topBefore | Select-String -Pattern "topResumedActivity=" | Select-Object -First 1
    Write-Output "native_top_before=$($topBeforeLine.Line.Trim())"
    # 登录页首次启动会展开设置，保存 HTTPS 后再填写账号。
    # 不使用固定边界坐标：Redroid 的 WebView 在首次绘制时可能改变控件高度，
    # 点击边界会让输入法丢失焦点，导致后续 input text 静默丢弃。
    $settingsInputMatch = [regex]::Matches($initialUi, 'class="android\.widget\.EditText"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"') | Select-Object -First 1
    $settingsSaveMatch = $null
    foreach ($button in [regex]::Matches($initialUi, 'class="android\.widget\.Button"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"')) {
        $buttonTop = [int]$button.Groups[2].Value
        if ($buttonTop -ge 250 -and $buttonTop -lt 500) {
            $settingsSaveMatch = $button
            break
        }
    }
    if ($null -eq $settingsInputMatch -or $null -eq $settingsSaveMatch) {
        throw "native HTTPS settings controls were not discovered"
    }
    $settingsInputX = [int](([int]$settingsInputMatch.Groups[1].Value + [int]$settingsInputMatch.Groups[3].Value) / 2)
    $settingsInputY = [int](([int]$settingsInputMatch.Groups[2].Value + [int]$settingsInputMatch.Groups[4].Value) / 2)
    $settingsSaveX = [int](([int]$settingsSaveMatch.Groups[1].Value + [int]$settingsSaveMatch.Groups[3].Value) / 2)
    $settingsSaveY = [int](([int]$settingsSaveMatch.Groups[2].Value + [int]$settingsSaveMatch.Groups[4].Value) / 2)
    Write-Output "native_settings_controls=input:$settingsInputX,$settingsInputY save:$settingsSaveX,$settingsSaveY"
    Invoke-Adb @("shell", "input", "tap", "$settingsInputX", "$settingsInputY") | Out-Null
    # Capacitor 将 https://localhost 保留给本地资源协议；使用 127.0.0.1 才会经 adb reverse 进入受控代理。
    # redroid 输入法会重排一次性 URL，按三段输入并留出 IME 刷新时间。
    foreach ($part in @("https", "://", "127.0.0.1")) {
        Invoke-Adb @("shell", "input", "text", $part) | Out-Null
        Start-Sleep -Milliseconds 300
    }
    Invoke-Adb @("shell", "input", "tap", "$settingsSaveX", "$settingsSaveY") | Out-Null
    Start-Sleep -Milliseconds 700
    Invoke-Adb @("shell", "uiautomator", "dump", "/sdcard/v539_native_configured.xml") | Out-Null
    $configuredUi = ((& $adb -s $Serial shell cat /sdcard/v539_native_configured.xml 2>$null) -join "")
    Write-Output "native_configured_ui_excerpt=$(($configuredUi -split '><' | Where-Object { $_ -match 'EditText|保存|登录|bounds=' } | Select-Object -First 20) -join ' | ')"
    # 保存后折叠设置面板，避免软键盘与长页面滚动改变账号控件坐标。
    # 点击设置按钮中心，避免在边界坐标上被 WebView/状态栏吞掉触摸。
    Invoke-Adb @("shell", "input", "tap", "650", "68") | Out-Null
    Write-Output "native_settings_close_center=650,68"
    $loginForm = Wait-RedroidLoginForm
    Write-Output $script:lastLoginFormDumpState
    $loginFormUi = $loginForm.Ui
    Write-Output "native_login_form_ui_excerpt=$(Get-RedactedUiExcerpt -Ui $loginFormUi -Pattern '用户名|密码|登录|bounds=' -MaxNodes 30)"
    $editMatches = $loginForm.EditMatches
    $loginButtonMatch = $loginForm.LoginButtonMatch
    $usernameLeft = [int]$editMatches[0].Groups[1].Value
    $usernameTop = [int]$editMatches[0].Groups[2].Value
    $usernameRight = [int]$editMatches[0].Groups[3].Value
    $usernameBottom = [int]$editMatches[0].Groups[4].Value
    $passwordLeft = [int]$editMatches[1].Groups[1].Value
    $passwordTop = [int]$editMatches[1].Groups[2].Value
    $passwordRight = [int]$editMatches[1].Groups[3].Value
    $passwordBottom = [int]$editMatches[1].Groups[4].Value
    $loginLeft = [int]$loginButtonMatch.Groups[1].Value
    $loginTop = [int]$loginButtonMatch.Groups[2].Value
    $loginRight = [int]$loginButtonMatch.Groups[3].Value
    $loginBottom = [int]$loginButtonMatch.Groups[4].Value
    $usernameX = [int](($usernameLeft + $usernameRight) / 2)
    $usernameY = [int](($usernameTop + $usernameBottom) / 2)
    $passwordX = [int](($passwordLeft + $passwordRight) / 2)
    $passwordY = [int](($passwordTop + $passwordBottom) / 2)
    $loginX = [int](($loginLeft + $loginRight) / 2)
    $loginY = [int](($loginTop + $loginBottom) / 2)
    Write-Output "native_login_form_centers=username:$usernameX,$usernameY password:$passwordX,$passwordY login:$loginX,$loginY"
    Invoke-Adb @("shell", "input", "tap", "$usernameX", "$usernameY") | Out-Null
    Invoke-Adb @("shell", "input", "text", "admin") | Out-Null
    # 键盘弹出会滚动 WebView；收起后重新读取密码框坐标，避免使用旧布局。
    Invoke-Adb @("shell", "input", "keyevent", "4") | Out-Null
    Start-Sleep -Milliseconds 300
    Invoke-Adb @("shell", "uiautomator", "dump", "/sdcard/v539_native_after_username.xml") | Out-Null
    $afterUsernameUi = ((& $adb -s $Serial shell cat /sdcard/v539_native_after_username.xml 2>$null) -join "")
    $afterUsernameEdits = [regex]::Matches($afterUsernameUi, 'class="android\.widget\.EditText"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"')
    if ($afterUsernameEdits.Count -lt 2) { throw "native password input was not discovered after username entry" }
    $afterPassword = $afterUsernameEdits[$afterUsernameEdits.Count - 1]
    $passwordX = [int](([int]$afterPassword.Groups[1].Value + [int]$afterPassword.Groups[3].Value) / 2)
    $passwordY = [int](([int]$afterPassword.Groups[2].Value + [int]$afterPassword.Groups[4].Value) / 2)
    Invoke-Adb @("shell", "input", "tap", "$passwordX", "$passwordY") | Out-Null
    Start-Sleep -Milliseconds 500
    Write-Output "native_password_focus_wait_ms=500"
    # redroid 的 password input 偶发吞掉 Windows 侧 `input text`；设备侧读取随机文件，
    # 再由 Android input 注入，避免参数转发丢失密码且不把密码放进宿主进程参数。
    $nativePasswordFile = "/data/local/tmp/v539-native-password-$([guid]::NewGuid().ToString('N'))"
    $nativePasswordInputScript = "/data/local/tmp/v539-native-password-input-$([guid]::NewGuid().ToString('N')).sh"
    Write-DeviceFile -RemotePath $nativePasswordFile -Content "admin"
Write-DeviceFile -RemotePath $nativePasswordInputScript -Content @'
#!/system/bin/sh
tr -d '\r' < "$1" | tr -d '\n' | sed 's/ /%s/g' | xargs -r input text
'@
    $nativePasswordFileBytes = ((& $adb -s $Serial shell sh -c "wc -c < $nativePasswordFile" 2>&1) -join " ").Trim()
    $nativePasswordByteMatch = [regex]::Match($nativePasswordFileBytes, '(\d+)\s*$')
    $nativePasswordPayloadLength = if ($nativePasswordByteMatch.Success) { [Math]::Max(0, [int64]$nativePasswordByteMatch.Groups[1].Value - 1) } else { 0 }
    Write-Output "native_password_file_bytes=$nativePasswordFileBytes"
    Write-Output "native_password_payload_length=$nativePasswordPayloadLength"
    $nativePasswordInputSucceeded = $false
    $nativePasswordInputError = ""
    for ($passwordAttempt = 1; $passwordAttempt -le 3; $passwordAttempt++) {
        try {
            $passwordOutput = & $adb -s $Serial shell sh $nativePasswordInputScript $nativePasswordFile 2>&1
            if ($LASTEXITCODE -eq 0) {
                $nativePasswordInputSucceeded = $true
                break
            }
            $nativePasswordInputError = ($passwordOutput -join " ").Trim()
        }
        catch {
            $nativePasswordInputError = $_.Exception.Message
        }
        Start-Sleep -Milliseconds 300
    }
    Write-Output "native_password_input_attempts=$passwordAttempt"
    if (-not $nativePasswordInputSucceeded) { throw "native password input failed: $nativePasswordInputError" }
    Write-Output "native_password_input_via_device=True"
    # 密码框的 Enter 路径由 LoginPage 直接提交，避免软键盘弹出后点击坐标漂移。
    Invoke-Adb @("shell", "input", "keyevent", "66") | Out-Null
    Invoke-Adb @("shell", "uiautomator", "dump", "/sdcard/v539_native_login_filled.xml") | Out-Null
    $loginFilledUi = ((& $adb -s $Serial shell cat /sdcard/v539_native_login_filled.xml 2>$null) -join "")
    Write-Output "native_login_filled_ui_excerpt=$(Get-RedactedUiExcerpt -Ui $loginFilledUi -Pattern 'EditText|admin|登录|bounds=' -MaxNodes 24)"
    # 登录请求在冷启动 WebView/代理下可能超过 2 秒；用有界条件等待区分真实错误与尚未完成。
    $ui = ""
    for ($loginAttempt = 0; $loginAttempt -lt 20; $loginAttempt++) {
        Start-Sleep -Milliseconds 500
        Invoke-Adb @("shell", "uiautomator", "dump", "/sdcard/v539_native_https.xml") | Out-Null
        $ui = ((& $adb -s $Serial shell cat /sdcard/v539_native_https.xml 2>$null) -join "")
        if ($ui -match 'text="项目"|text="新建"|登录失败|服务暂时不可用|账号或密码错误|SSL|网络') { break }
    }
    $loginReady = $ui -match 'text="项目"|text="新建"'
    $loginError = $ui -match "登录失败|服务暂时不可用|账号或密码错误|SSL|网络"
    $uiPackage = ([regex]::Match($ui, 'package="([^"]+)"')).Groups[1].Value
    $projectCreated = $false
    $editorVisible = $false
    Write-Output "controlled_backend_health=$healthReady"
    Write-Output "https_proxy_ready=True"
    Write-Output "adb_reverse_443=$reverseAdded"
    Write-Output "native_login_project_ready=$loginReady"
    Write-Output "native_login_error_visible=$loginError"
    Write-Output "native_ui_package=$uiPackage"
    Write-Output "native_login_ui_excerpt=$(($ui -split '><' | Where-Object { $_ -match '登录|项目|新建|服务|网络|SSL|错误|后端' } | Select-Object -First 20) -join ' | ')"
    if ($uiPackage -ne "com.newdocketcut.app") { throw "native UI package mismatch: $uiPackage" }
    if ($loginError) { throw "native login error is visible" }
    if ($loginReady) {
        # redroid 的 WebView 输入框偶发在首击后尚未获得焦点；有界重试避免将输入竞态误报为创建 API 失败。
        $beforeCreateUi = ""
        $projectInputReady = $false
        for ($inputAttempt = 0; $inputAttempt -lt 4; $inputAttempt++) {
            Invoke-Adb @("shell", "input", "tap", "280", "205") | Out-Null
            Start-Sleep -Milliseconds 400
            Invoke-Adb @("shell", "input", "keyevent", "123") | Out-Null
            for ($deleteAttempt = 0; $deleteAttempt -lt 32; $deleteAttempt++) {
                Invoke-Adb @("shell", "input", "keyevent", "67") | Out-Null
            }
            Invoke-Adb @("shell", "input", "text", $projectName) | Out-Null
            Start-Sleep -Milliseconds 350
            Invoke-Adb @("shell", "uiautomator", "dump", "/sdcard/v539_native_before_create.xml") | Out-Null
            $beforeCreateUi = ((& $adb -s $Serial shell cat /sdcard/v539_native_before_create.xml 2>$null) -join "")
            if ($beforeCreateUi -match $projectNamePattern) {
                $projectInputReady = $true
                break
            }
        }
        Write-Output "native_project_input_value=$projectInputReady"
        if (-not $projectInputReady) { throw "native HTTPS project name input was not confirmed" }
        Invoke-Adb @("shell", "screencap", "-p", "/sdcard/v539_native_before_create.png") | Out-Null
        & $adb -s $Serial pull /sdcard/v539_native_before_create.png (Join-Path $tempRoot "native_before_create.png") 2>&1 | Out-Null
        $projectUi = ""
        $projectCreateRequestBaseline = Get-ProjectCreateRequestCount
        $projectCreateRequestSeen = $false
        $projectCreateRequestCount = $projectCreateRequestBaseline
        $projectCreateRequestRecords = @()
        for ($createAttempt = 0; $createAttempt -lt 4 -and -not $projectCreateRequestSeen; $createAttempt++) {
            # 每次点击前重新读取 UI，避免键盘收起后固定坐标落在旧布局。
            Invoke-Adb @("shell", "uiautomator", "dump", "/sdcard/v539_native_create_attempt.xml") | Out-Null
            $createUi = ((& $adb -s $Serial shell cat /sdcard/v539_native_create_attempt.xml 2>$null) -join "")
            if ($createUi -notmatch $projectNamePattern) {
                Invoke-Adb @("shell", "input", "tap", "280", "205") | Out-Null
                Start-Sleep -Milliseconds 250
                Invoke-Adb @("shell", "input", "keyevent", "123") | Out-Null
                for ($deleteAttempt = 0; $deleteAttempt -lt 32; $deleteAttempt++) {
                    Invoke-Adb @("shell", "input", "keyevent", "67") | Out-Null
                }
                Invoke-Adb @("shell", "input", "text", $projectName) | Out-Null
                Start-Sleep -Milliseconds 350
                Invoke-Adb @("shell", "uiautomator", "dump", "/sdcard/v539_native_create_attempt.xml") | Out-Null
                $createUi = ((& $adb -s $Serial shell cat /sdcard/v539_native_create_attempt.xml 2>$null) -join "")
            }
            $buttonMatch = [regex]::Match($createUi, 'text="新建"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"')
            $tapX = 645
            $tapY = 205
            if ($buttonMatch.Success) {
                $tapX = [int](([int]$buttonMatch.Groups[1].Value + [int]$buttonMatch.Groups[3].Value) / 2)
                $tapY = [int](([int]$buttonMatch.Groups[2].Value + [int]$buttonMatch.Groups[4].Value) / 2)
            }
            Invoke-Adb @("shell", "input", "tap", "$tapX", "$tapY") | Out-Null
            # 以受控代理的 201 记录作为提交事实；UI 尚未刷新时不能再发送 Enter，
            # 否则同一次点击可能重复创建同名项目。
            for ($attempt = 0; $attempt -lt 30; $attempt++) {
                $projectCreateRequestCount = Get-ProjectCreateRequestCount
                if ($projectCreateRequestCount -gt $projectCreateRequestBaseline) {
                    $projectCreateRequestSeen = $true
                    break
                }
                Invoke-Adb @("shell", "uiautomator", "dump", "/sdcard/v539_native_project.xml") | Out-Null
                $projectUi = ((& $adb -s $Serial shell cat /sdcard/v539_native_project.xml 2>$null) -join "")
                if ($projectUi -match $projectNamePattern -and $projectUi -notmatch 'class="android\.widget\.EditText"[^>]*text="[^"]*' + $projectNamePattern) {
                    # UI 已切到项目列表时可继续等待代理记录，避免把输入框回显当成创建成功。
                    $projectCreateRequestCount = Get-ProjectCreateRequestCount
                    if ($projectCreateRequestCount -gt $projectCreateRequestBaseline) {
                        $projectCreateRequestSeen = $true
                        break
                    }
                }
                Start-Sleep -Milliseconds 500
            }
        }
        $projectCreateRequestRecords = @(Get-ProjectCreateRequestRecords)
        $projectCreateRequestCount = $projectCreateRequestRecords.Count
        $projectCreateRequestDelta = $projectCreateRequestCount - $projectCreateRequestBaseline
        Write-Output "native_project_create_request_count=$projectCreateRequestDelta"
        if ($projectCreateRequestDelta -ne 1) {
            throw "controlled native project create request count was not exactly one: $projectCreateRequestDelta"
        }
        for ($attempt = 0; $attempt -lt 30; $attempt++) {
            Invoke-Adb @("shell", "uiautomator", "dump", "/sdcard/v539_native_project.xml") | Out-Null
            $projectUi = ((& $adb -s $Serial shell cat /sdcard/v539_native_project.xml 2>$null) -join "")
            if ($projectUi -match $projectNamePattern) { break }
            Start-Sleep -Milliseconds 500
        }
        Invoke-Adb @("shell", "screencap", "-p", "/sdcard/v539_native_project.png") | Out-Null
        & $adb -s $Serial pull /sdcard/v539_native_project.png (Join-Path $tempRoot "native_project.png") 2>&1 | Out-Null
        $projectCreated = $projectUi -match $projectNamePattern
        $projectUiRecovered = $false
        if (-not $projectCreated) {
            # POST 已确认成功但 WebView 列表可能未完成刷新；重启当前壳只重读项目列表，
            # 不再次点击“新建”，避免把 UI 重载误变成重复创建。
            Invoke-Adb @("shell", "am", "force-stop", "com.newdocketcut.app") | Out-Null
            Invoke-Adb @("shell", "am", "start", "-W", "-n", "com.newdocketcut.app/.MainActivity") | Out-Null
            for ($attempt = 0; $attempt -lt 30; $attempt++) {
                Invoke-Adb @("shell", "uiautomator", "dump", "/sdcard/v539_native_project_recovery.xml") | Out-Null
                $projectUi = ((& $adb -s $Serial shell cat /sdcard/v539_native_project_recovery.xml 2>$null) -join "")
                if ($projectUi -match $projectNamePattern) {
                    $projectCreated = $true
                    $projectUiRecovered = $true
                    break
                }
                Start-Sleep -Milliseconds 500
            }
        }
        Write-Output "native_project_ui_recovery=$projectUiRecovered"
        Write-Output "native_project_created=$projectCreated"
         if ($projectUi -match $projectNamePattern) {
             $projectCardPattern = 'text="' + $projectNamePattern + '"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"'
             $projectCardMatch = [regex]::Match($projectUi, $projectCardPattern)
             if (-not $projectCardMatch.Success) { throw "native project card bounds were not found" }
             $projectCardX = [int](([int]$projectCardMatch.Groups[1].Value + [int]$projectCardMatch.Groups[3].Value) / 2)
             $projectCardY = [int](([int]$projectCardMatch.Groups[2].Value + [int]$projectCardMatch.Groups[4].Value) / 2)
             Invoke-Adb @("shell", "input", "tap", "$projectCardX", "$projectCardY") | Out-Null
             $editorUi = ""
             for ($attempt = 0; $attempt -lt 20; $attempt++) {
                 Invoke-Adb @("shell", "uiautomator", "dump", "/sdcard/v539_native_editor.xml") | Out-Null
                 $editorUi = ((& $adb -s $Serial shell cat /sdcard/v539_native_editor.xml 2>$null) -join "")
                 if ($editorUi -match 'package="com\.newdocketcut\.app"' -and $editorUi -match 'text="[^"]*素材"') { break }
                 Start-Sleep -Milliseconds 500
             }
             $editorVisible = $editorUi -match 'package="com\.newdocketcut\.app"' -and $editorUi -match 'text="[^"]*素材"'
         }
        Write-Output "native_editor_page_visible=$editorVisible"
        Write-Output "native_project_name=$projectName"
        Write-Output "native_project_ui_excerpt=$(($projectUi -split '><' | Where-Object { $_ -match ($projectNamePattern + '|错误|失败|新建|项目|剪辑|素材|时间线') } | Select-Object -First 20) -join ' | ')"
        Write-Output "native_project_ui_bytes=$($projectUi.Length)"
        Write-Output "native_editor_ui_excerpt=$(($editorUi -split '><' | Where-Object { $_ -match '剪辑|素材|导出|时间线|错误|失败' } | Select-Object -First 20) -join ' | ')"
        Write-Output "native_editor_ui_bytes=$($editorUi.Length)"
    }
    else {
        Write-Output "native_https_ui_excerpt=$(($ui -split '><' | Where-Object { $_ -match '登录失败|服务暂时|账号或密码|后端地址' } | Select-Object -First 8) -join ' | ')"
        $log = & $adb -s $Serial logcat -d -t 200 2>$null | Select-String -Pattern "SSL|cleartext|com.newdocketcut" | Select-Object -Last 10
        $log | ForEach-Object { Write-Output "native_log=$($_.Line)" }
    }
    $proxyRequests = @()
    if ([IO.File]::Exists($proxyRequestLog)) { $proxyRequests = @(Get-Content -LiteralPath $proxyRequestLog) }
    $nativeHttpsRequestCount = @($proxyRequests | Where-Object { $_ -notmatch '^GET /health' }).Count
    Write-Output "native_https_request_count=$nativeHttpsRequestCount"
    if ($nativeHttpsRequestCount -lt 1) { throw "redroid app produced no HTTPS proxy API request" }
    if (-not $loginReady) { throw "native HTTPS login/project page was not ready" }
    if (-not $projectCreated) { throw "native HTTPS project creation was not confirmed" }
    if (-not $editorVisible) { throw "native HTTPS editor page was not confirmed" }

    # V47：在 source API 导入之前，实际触发 Capacitor 相册选择器并走 WebView 上传路径。
    # 该链路只验证 5554 redroid 的原生 Intent/插件行为，不宣称实体设备或物理触控验收。
    Invoke-Adb @("shell", "uiautomator", "dump", "/sdcard/v539_native_gallery_tab.xml") | Out-Null
    $galleryTabUi = ((& $adb -s $Serial shell cat /sdcard/v539_native_gallery_tab.xml 2>$null) -join "")
    $galleryTabMatch = [regex]::Match($galleryTabUi, 'text="[^"]*素材"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"')
    if (-not $galleryTabMatch.Success) { throw "native gallery media tab was not found" }
    $galleryTabX = [int](([int]$galleryTabMatch.Groups[1].Value + [int]$galleryTabMatch.Groups[3].Value) / 2)
    $galleryTabY = [int](([int]$galleryTabMatch.Groups[2].Value + [int]$galleryTabMatch.Groups[4].Value) / 2)
    Invoke-Adb @("shell", "input", "tap", "$galleryTabX", "$galleryTabY") | Out-Null
    $galleryButtonUi = ""
    $galleryButtonVisible = $false
    $galleryButtonMatch = $null
    for ($attempt = 0; $attempt -lt 20; $attempt++) {
        Invoke-Adb @("shell", "uiautomator", "dump", "/sdcard/v539_native_gallery_button.xml") | Out-Null
        $galleryButtonUi = ((& $adb -s $Serial shell cat /sdcard/v539_native_gallery_button.xml 2>$null) -join "")
        $galleryButtonMatch = [regex]::Match($galleryButtonUi, 'text="[^"]*相册"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"')
        if ($galleryButtonMatch.Success) { $galleryButtonVisible = $true; break }
        Start-Sleep -Milliseconds 500
    }
    Write-Output "native_gallery_button_visible=$galleryButtonVisible"
    if (-not $galleryButtonVisible) { throw "native gallery button was not visible" }
    $galleryButtonX = [int](([int]$galleryButtonMatch.Groups[1].Value + [int]$galleryButtonMatch.Groups[3].Value) / 2)
    $galleryButtonY = [int](([int]$galleryButtonMatch.Groups[2].Value + [int]$galleryButtonMatch.Groups[4].Value) / 2)
    Invoke-Adb @("shell", "input", "tap", "$galleryButtonX", "$galleryButtonY") | Out-Null
    $galleryPickerUi = ""
    $galleryPickerVisible = $false
    $gallerySelected = $false
    $galleryFilePattern = [regex]::Escape($galleryName)
    for ($attempt = 0; $attempt -lt 30; $attempt++) {
        Invoke-Adb @("shell", "uiautomator", "dump", "/sdcard/v539_native_gallery_picker.xml") | Out-Null
        $galleryPickerUi = ((& $adb -s $Serial shell cat /sdcard/v539_native_gallery_picker.xml 2>$null) -join "")
        $pickerPackageMatch = [regex]::Match($galleryPickerUi, 'package="([^"]+)"')
        $pickerPackage = if ($pickerPackageMatch.Success) { $pickerPackageMatch.Groups[1].Value } else { "" }
        if ($pickerPackage -and $pickerPackage -ne "com.newdocketcut.app" -and $galleryPickerUi -match "相册|照片|视频|选择|$galleryFilePattern") {
            $galleryPickerVisible = $true
        }
        # Android Photo Picker/系统文档选择器可能先显示权限确认，按动态 bounds 点击允许。
        if ($galleryPickerUi -match 'text="(允许|Allow|仅在使用时允许)"') {
            $allowMatch = [regex]::Match($galleryPickerUi, 'text="(允许|Allow|仅在使用时允许)"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"')
            if ($allowMatch.Success) {
                $allowX = [int](([int]$allowMatch.Groups[2].Value + [int]$allowMatch.Groups[4].Value) / 2)
                $allowY = [int](([int]$allowMatch.Groups[3].Value + [int]$allowMatch.Groups[5].Value) / 2)
                Invoke-Adb @("shell", "input", "tap", "$allowX", "$allowY") | Out-Null
                Start-Sleep -Milliseconds 500
                continue
            }
        }
        # Android 13 Photo Picker 的视频卡片不暴露文件名，只提供 content-desc（视频时间/时长）。
        # 受控素材刚完成媒体扫描并按最近时间排序，单选时点击第一张视频卡片，随后必须回到本应用。
        $galleryCardMatch = [regex]::Match($galleryPickerUi, 'content-desc="视频[^"]*"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"')
        if ($galleryCardMatch.Success) {
            $galleryCardX = [int](([int]$galleryCardMatch.Groups[1].Value + [int]$galleryCardMatch.Groups[3].Value) / 2)
            $galleryCardY = [int](([int]$galleryCardMatch.Groups[2].Value + [int]$galleryCardMatch.Groups[4].Value) / 2)
            Invoke-Adb @("shell", "input", "tap", "$galleryCardX", "$galleryCardY") | Out-Null
            for ($returnAttempt = 0; $returnAttempt -lt 20; $returnAttempt++) {
                Invoke-Adb @("shell", "uiautomator", "dump", "/sdcard/v539_native_gallery_return.xml") | Out-Null
                $galleryReturnUi = ((& $adb -s $Serial shell cat /sdcard/v539_native_gallery_return.xml 2>$null) -join "")
                $returnPackage = ([regex]::Match($galleryReturnUi, 'package="([^"]+)"')).Groups[1].Value
                if ($returnPackage -eq "com.newdocketcut.app") {
                    $gallerySelected = $true
                    break
                }
                Start-Sleep -Milliseconds 300
            }
            if ($gallerySelected) { break }
        }
        Start-Sleep -Milliseconds 500
    }
    Write-Output "native_gallery_picker_visible=$galleryPickerVisible"
    Write-Output "native_gallery_selected=$gallerySelected"
    Write-Output "native_gallery_picker_ui_excerpt=$(($galleryPickerUi -split '><' | Where-Object { $_ -match '相册|照片|视频|选择|允许|$galleryFilePattern|bounds=' } | Select-Object -First 30) -join ' | ')"
    if (-not $galleryPickerVisible) { throw "native gallery picker was not visible" }
    if (-not $gallerySelected) { throw "native gallery media was not selected: $galleryName" }
    $galleryUploadHttp = ""
    for ($attempt = 0; $attempt -lt 30; $attempt++) {
        if ([IO.File]::Exists($proxyRequestLog)) {
            $galleryUploadLine = @(Get-Content -LiteralPath $proxyRequestLog | Where-Object { $_ -match '^POST /api/projects/[^/]+/sources/upload -> (\d+)$' } | Select-Object -Last 1)
            if ($galleryUploadLine.Count -eq 1) {
                $galleryUploadHttp = ([regex]::Match($galleryUploadLine[0], '-> (\d+)$')).Groups[1].Value
                break
            }
        }
        Start-Sleep -Milliseconds 500
    }
    Write-Output "native_gallery_upload_http=$galleryUploadHttp"
    if ($galleryUploadHttp -ne "202") { throw "native gallery upload did not return HTTP 202: $galleryUploadHttp" }

    # 原生登录/编辑器已由 5554 UI 确认；媒体链路单独使用同一受控 HTTPS 会话验证，
    # 不把宿主 API 驱动误报为原生触控导入证据。
    $apiBase = "https://127.0.0.1:$proxyPort"
    $apiSession = [Microsoft.PowerShell.Commands.WebRequestSession]::new()
    $apiLogin = Invoke-ControlledJson -ApiBase $apiBase -Path "/api/login" -Method "POST" -Body @{ username = "admin"; password = "admin" } -Session $apiSession
    Assert-ControlledStatus -Response $apiLogin -Expected @(200) -Operation "controlled login"
    Write-Output "native_host_login_status=$($apiLogin.StatusCode)"

    $projectsResponse = Invoke-ControlledJson -ApiBase $apiBase -Path "/api/projects" -Session $apiSession
    Assert-ControlledStatus -Response $projectsResponse -Expected @(200) -Operation "controlled project list"
    $projectCandidates = @($projectsResponse.Json.projects | Where-Object { $_.name -eq $projectName })
    if ($projectCandidates.Count -ne 1 -or $null -eq $projectCandidates[0].id) { throw "controlled native project was not uniquely found" }
    $projectId = [int64]$projectCandidates[0].id
    Write-Output "native_host_project_id=$projectId"

    # 相册上传由 WebView 发起；先按后端保存路径中的唯一 gallery-<timestamp>.mp4 找到候选，
    # 再用本轮受控相册素材的完整 SHA-256 绑定身份，防止设备中残留旧视频造成误报。
    $gallerySourceStatus = ""
    $gallerySourceRecord = $null
    for ($attempt = 0; $attempt -lt 120; $attempt++) {
        $gallerySourcesResponse = Invoke-ControlledJson -ApiBase $apiBase -Path "/api/projects/$projectId/sources" -Session $apiSession
        Assert-ControlledStatus -Response $gallerySourcesResponse -Expected @(200) -Operation "native gallery source status"
        $galleryCandidates = @($gallerySourcesResponse.Json.sources | Where-Object { [string]$_.path -match 'gallery-\d+\.mp4$' })
        if ($galleryCandidates.Count -gt 1) { throw "native gallery upload created multiple candidate sources" }
        if ($galleryCandidates.Count -eq 1) {
            $gallerySourceRecord = $galleryCandidates[0]
            $gallerySourceStatus = [string]$gallerySourceRecord.status
            if ($gallerySourceStatus -eq "ready" -or $gallerySourceStatus -eq "failed") { break }
        }
        Start-Sleep -Milliseconds 500
    }
    $gallerySourcePath = if ($null -ne $gallerySourceRecord) { [string]$gallerySourceRecord.path } else { "" }
    $gallerySourceName = if ($gallerySourcePath) { Split-Path -Leaf $gallerySourcePath } else { "" }
    Write-Output "native_gallery_source_name=$gallerySourceName"
    Write-Output "native_gallery_source_status=$gallerySourceStatus"
    if ($gallerySourceName -notmatch '^\d+_gallery-\d+\.mp4$') { throw "native gallery source path was not uniquely bound: $gallerySourcePath" }
    if ($gallerySourceStatus -ne "ready") { throw "native gallery source did not reach ready: $gallerySourceStatus" }
    if (-not (Test-Path -LiteralPath $gallerySourcePath -PathType Leaf)) { throw "native gallery source file was not found: $gallerySourcePath" }
    $gallerySourceHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $gallerySourcePath).Hash
    $gallerySourceHashMatch = $gallerySourceHash -eq $gallerySampleHash
    Write-Output "native_gallery_source_hash_match=$gallerySourceHashMatch"
    if (-not $gallerySourceHashMatch) { throw "native gallery source hash did not match the controlled picker fixture" }

    $importResponse = Invoke-ControlledJson -ApiBase $apiBase -Path "/api/projects/$projectId/sources/import" -Method "POST" -Body @{ path = $samplePath } -Session $apiSession
    Assert-ControlledStatus -Response $importResponse -Expected @(202) -Operation "controlled source import"
    if ($null -eq $importResponse.Json.id) { throw "controlled import response did not contain source id" }
    $sourceId = [int64]$importResponse.Json.id
    Write-Output "native_host_import_http=$($importResponse.StatusCode)"
    Write-Output "native_host_source_id=$sourceId"

    $sourceStatus = ""
    $sourceRecord = $null
    for ($attempt = 0; $attempt -lt 120; $attempt++) {
        $sourcesResponse = Invoke-ControlledJson -ApiBase $apiBase -Path "/api/projects/$projectId/sources" -Session $apiSession
        Assert-ControlledStatus -Response $sourcesResponse -Expected @(200) -Operation "controlled source status"
        $sourceRecord = @($sourcesResponse.Json.sources | Where-Object { [int64]$_.id -eq $sourceId } | Select-Object -First 1)
        if ($sourceRecord.Count -eq 1) {
            $sourceStatus = [string]$sourceRecord[0].status
            if ($sourceStatus -eq "ready" -or $sourceStatus -eq "failed") { break }
        }
        Start-Sleep -Milliseconds 500
    }
    if ($sourceStatus -ne "ready") { throw "controlled source did not reach ready: $sourceStatus" }
    if ([double]$sourceRecord[0].duration_sec -le 0) { throw "controlled source duration is not positive" }
    Write-Output "native_host_import_status=ready"
    Write-Output "native_host_import_duration_sec=$($sourceRecord[0].duration_sec)"

    # 导入已达到 ready 后，重新进入原生素材页确认当前 WebView 能看到该源。
    # 这是受控 redroid UI 证据，不等同于原生相册或物理触控验收。
    $mediaTabUi = ""
    $mediaTabMatch = $null
    # 相册插件回收 IONCAMRLoadingActivity 与 WebView 刷新可能跨越数个网络轮询，
    # 这里用有界条件等待而非固定短 sleep，避免把启动中的 progressBar 误判为媒体页缺失。
    for ($attempt = 0; $attempt -lt 120; $attempt++) {
        $mediaTabUi = Get-UiXmlIfAvailable -RemotePath "/sdcard/v539_native_media_tab.xml"
        $mediaTabMatch = [regex]::Match($mediaTabUi, 'text="[^"]*素材"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"')
        if ($mediaTabMatch.Success) { break }
        Start-Sleep -Milliseconds 500
    }
    $mediaTabRecovered = $false
    if (-not $mediaTabMatch.Success) {
        $loadingActivity = ((& $adb -s $Serial shell dumpsys activity activities 2>$null | Select-String -Pattern 'topResumedActivity|mResumedActivity' | Select-Object -First 2) -join ' ')
        if ($loadingActivity -match 'IONCAMRLoadingActivity') {
            # 相册插件偶发在 source 已 ready 后仍停留 loading Activity；返回只关闭插件，
            # 不重复点击相册或创建项目，再重新观察当前 WebView。
            Invoke-Adb @("shell", "input", "keyevent", "4") | Out-Null
            for ($attempt = 0; $attempt -lt 30; $attempt++) {
                $mediaTabUi = Get-UiXmlIfAvailable -RemotePath "/sdcard/v539_native_media_tab_recovery.xml"
                $mediaTabMatch = [regex]::Match($mediaTabUi, 'text="[^"]*素材"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"')
                if ($mediaTabMatch.Success) {
                    $mediaTabRecovered = $true
                    break
                }
                Start-Sleep -Milliseconds 500
            }
        }
    }
    Write-Output "native_media_tab_ui_excerpt=$(($mediaTabUi -split '><' | Where-Object { $_ -match '剪辑|素材|媒体|导出|项目|时间线|编辑|tab|button|bounds=' } | Select-Object -First 40) -join ' | ')"
    $mediaTopActivity = ((& $adb -s $Serial shell dumpsys activity activities 2>$null | Select-String -Pattern 'topResumedActivity|mResumedActivity' | Select-Object -First 2) -join ' ')
    Write-Output "native_media_top_activity=$mediaTopActivity"
    Write-Output "native_media_tab_recovery=$mediaTabRecovered"
    if (-not $mediaTabMatch.Success) { throw "native media tab was not found" }
    $mediaTapX = [int](([int]$mediaTabMatch.Groups[1].Value + [int]$mediaTabMatch.Groups[3].Value) / 2)
    $mediaTapY = [int](([int]$mediaTabMatch.Groups[2].Value + [int]$mediaTabMatch.Groups[4].Value) / 2)
    Invoke-Adb @("shell", "input", "tap", "$mediaTapX", "$mediaTapY") | Out-Null
    $nativeMediaUi = ""
    $nativeMediaUiVisible = $false
    for ($attempt = 0; $attempt -lt 20; $attempt++) {
        Invoke-Adb @("shell", "uiautomator", "dump", "/sdcard/v539_native_media.xml") | Out-Null
        $nativeMediaUi = ((& $adb -s $Serial shell cat /sdcard/v539_native_media.xml 2>$null) -join "")
        if ($nativeMediaUi -match [regex]::Escape($sampleName)) {
            $nativeMediaUiVisible = $true
            break
        }
        Start-Sleep -Milliseconds 500
    }
    Write-Output "native_media_ui_visible=$nativeMediaUiVisible"
    Write-Output "native_media_ui_source_name=$sampleName"
    if (-not $nativeMediaUiVisible) { throw "native media UI did not show imported source: $sampleName" }

    $appendResponse = Invoke-ControlledJson -ApiBase $apiBase -Path "/api/projects/$projectId/clips" -Method "POST" -Body @{ source_id = $sourceId } -Session $apiSession
    Assert-ControlledStatus -Response $appendResponse -Expected @(201) -Operation "controlled clip append"
    $clipCount = @($appendResponse.Json.clips).Count
    if ($clipCount -lt 1) { throw "controlled clip append returned no clips" }
    $matchingClipCount = @($appendResponse.Json.clips | Where-Object { [int64]$_.source_id -eq $sourceId }).Count
    if ($matchingClipCount -lt 1) { throw "controlled clip append response was not bound to source $sourceId" }
    Write-Output "native_host_append_clip_count=$clipCount"

    # P-03 受控替代测量：对当前导入源执行 100 次中线帧请求，记录 HTTP 端到端延迟。
    # 该数据只代表 redroid + 本机受控后端，不代表实体手机 GPU/CPU 或真实 NAS。
    $frameDurationSec = [double]$sourceRecord[0].duration_sec
    Write-Output "redroid_p03_fixture_duration_sec=$($frameDurationSec.ToString('0.###', [Globalization.CultureInfo]::InvariantCulture))"
    $frameSamples = Get-FrameSampleSeconds -DurationSec $frameDurationSec -Count 100 -SafetyWindowRatio 0.75
    $frameWindowSec = [double]$frameSamples.WindowSec
    Write-Output "redroid_p03_frame_window_sec=$($frameWindowSec.ToString('0.####################', [Globalization.CultureInfo]::InvariantCulture))"
    Write-Output "redroid_p03_frame_sampling_method=midpoint_safe_window"
    Write-Output "redroid_p03_frame_sample_count=$($frameSamples.SampleCount)"
    $frameLatenciesMs = [System.Collections.Generic.List[int64]]::new()
    for ($frameIndex = 0; $frameIndex -lt 100; $frameIndex++) {
        $frameSecText = [string]$frameSamples.SampleTexts[$frameIndex]
        $frameStopwatch = [Diagnostics.Stopwatch]::StartNew()
        $frameResponse = Invoke-ControlledBinary -ApiBase $apiBase -Path "/api/projects/$projectId/sources/$sourceId/frame?sec=$frameSecText" -Session $apiSession
        $frameStopwatch.Stop()
        if ([int]$frameResponse.StatusCode -ne 200) {
            throw "controlled frame request returned HTTP $($frameResponse.StatusCode) at sec=$frameSecText"
        }
        $frameLatenciesMs.Add([int64][Math]::Ceiling($frameStopwatch.Elapsed.TotalMilliseconds))
    }
    $sortedFrameLatenciesMs = @($frameLatenciesMs | Sort-Object)
    if ($sortedFrameLatenciesMs.Count -ne 100) { throw "controlled frame benchmark returned $($sortedFrameLatenciesMs.Count) samples" }
    $p50Frame = Get-PercentileValue -SortedValues $sortedFrameLatenciesMs -Percentile 0.50
    $p95Frame = Get-PercentileValue -SortedValues $sortedFrameLatenciesMs -Percentile 0.95
    $p99Frame = Get-PercentileValue -SortedValues $sortedFrameLatenciesMs -Percentile 0.99
    Write-Output "redroid_p03_frame_count=$($sortedFrameLatenciesMs.Count)"
    Write-Output "redroid_p03_frame_percentile_method=linear_interpolation"
    Write-Output "redroid_p03_frame_p50_ms=$p50Frame"
    Write-Output "redroid_p03_frame_p95_ms=$p95Frame"
    Write-Output "redroid_p03_frame_p99_ms=$p99Frame"

    $checkResponse = Invoke-ControlledJson -ApiBase $apiBase -Path "/api/projects/$projectId/export/check" -Session $apiSession
    Assert-ControlledStatus -Response $checkResponse -Expected @(200) -Operation "controlled export check"
    if (-not [bool]$checkResponse.Json.ok) { throw "controlled export precheck failed" }
    Write-Output "native_host_export_check_ok=True"

    $exportResolution = if ($RealisticPerformance) { "1080p" } else { "480p" }
    Write-Output "redroid_p08_fixture_duration_sec=$($frameDurationSec.ToString('0.###', [Globalization.CultureInfo]::InvariantCulture))"
    Write-Output "redroid_p08_resolution=$exportResolution"
    $exportStopwatch = [Diagnostics.Stopwatch]::StartNew()
    $exportResponse = Invoke-ControlledJson -ApiBase $apiBase -Path "/api/projects/$projectId/export" -Method "POST" -Body @{ resolution = $exportResolution; fps = 30; bitrate = "1M"; vcodec = "libx264" } -Session $apiSession
    Assert-ControlledStatus -Response $exportResponse -Expected @(202) -Operation "controlled export start"
    if ($null -eq $exportResponse.Json.export_id) { throw "controlled export response did not contain export id" }
    $exportId = [int64]$exportResponse.Json.export_id
    Write-Output "native_host_export_http=$($exportResponse.StatusCode)"
    Write-Output "native_host_export_id=$exportId"

    $exportStatus = ""
    $exportState = $null
    for ($attempt = 0; $attempt -lt 180; $attempt++) {
        $statusResponse = Invoke-ControlledJson -ApiBase $apiBase -Path "/api/projects/$projectId/export" -Session $apiSession
        Assert-ControlledStatus -Response $statusResponse -Expected @(200) -Operation "controlled export status"
        $exportState = $statusResponse.Json
        $exportStatus = [string]$exportState.status
        if ($null -eq $exportState.export_id -or [int64]$exportState.export_id -ne $exportId) { throw "controlled export status was not bound to export $exportId" }
        if ($exportStatus -in @("done", "failed", "cancelled")) { break }
        Start-Sleep -Milliseconds 500
    }
    if ($exportStatus -ne "done") { throw "controlled export did not reach done: $exportStatus" }
    $exportStopwatch.Stop()
    Write-Output "redroid_p08_export_elapsed_ms=$([int64][Math]::Ceiling($exportStopwatch.Elapsed.TotalMilliseconds))"
    $exportPath = Join-Path (Join-Path $dataDir "export") "$exportId.mp4"
    if (-not (Test-Path -LiteralPath $exportPath -PathType Leaf)) { throw "controlled export file missing" }
    $exportInfo = Get-Item -LiteralPath $exportPath
    if ($exportInfo.Length -le 0) { throw "controlled export file is empty" }
    $exportProbeResult = Invoke-MediaCommand -FilePath $ffprobe -Arguments @(
        "-v", "error", "-select_streams", "v:0",
        "-show_entries", "stream=codec_name,width,height,avg_frame_rate",
        "-show_entries", "format=duration", "-of", "json", $exportPath
    )
    $exportProbeLines = @($exportProbeResult.Output)
    if ($exportProbeResult.TimedOut -or $exportProbeResult.ExitCode -ne 0) { throw "controlled export ffprobe failed: $($exportProbeLines -join ' ')" }
    try { $exportProbe = ($exportProbeLines -join "`n") | ConvertFrom-Json }
    catch { throw "controlled export ffprobe JSON was invalid" }
    $exportStream = @($exportProbe.streams | Select-Object -First 1)
    if ($exportStream.Count -ne 1) { throw "controlled export ffprobe returned no video stream" }
    $exportProbeFpsParts = ([string]$exportStream[0].avg_frame_rate) -split '/'
    if ($exportProbeFpsParts.Count -ne 2 -or [double]$exportProbeFpsParts[1] -eq 0) {
        throw "controlled export ffprobe frame rate was invalid"
    }
    $exportProbeFps = [double]$exportProbeFpsParts[0] / [double]$exportProbeFpsParts[1]
    try { $probeDuration = [double]::Parse([string]$exportProbe.format.duration, [Globalization.CultureInfo]::InvariantCulture) }
    catch { throw "controlled export duration was not numeric: $($exportProbe.format.duration)" }
    if ($probeDuration -le 0) { throw "controlled export duration is not positive" }
    $expectedExportHeight = if ($RealisticPerformance) { 1080 } else { 480 }
    if ([string]$exportStream[0].codec_name -ne "h264" -or [int]$exportStream[0].height -ne $expectedExportHeight) {
        throw "controlled export ffprobe codec or height did not match the selected profile"
    }
    Write-Output "native_host_export_status=done"
    Write-Output "controlled_export_bytes=$($exportInfo.Length)"
    Write-Output "redroid_p08_probe_codec=$($exportStream[0].codec_name)"
    Write-Output "redroid_p08_probe_width=$($exportStream[0].width)"
    Write-Output "redroid_p08_probe_height=$($exportStream[0].height)"
    Write-Output "redroid_p08_probe_fps=$($exportProbeFps.ToString('0.###', [Globalization.CultureInfo]::InvariantCulture))"
    Write-Output "controlled_export_probe_duration_sec=$($probeDuration.ToString('0.###', [Globalization.CultureInfo]::InvariantCulture))"
}
catch {
    $mainError = $_
    throw
}
finally {
    if ($redroidIdentityVerified) {
        try {
            & $adb -s $Serial shell am force-stop com.newdocketcut.app 2>&1 | Out-Null
            if ($LASTEXITCODE -ne 0) { throw "adb force-stop exit $LASTEXITCODE" }
        } catch { $cleanupStatus.app_force_stop = $false; Record-CleanupError -Name "app_force_stop" -ErrorRecord $_ }
        try {
            & $adb -s $Serial shell pm clear com.newdocketcut.app 2>&1 | Out-Null
            if ($LASTEXITCODE -ne 0) { throw "adb pm clear exit $LASTEXITCODE" }
        } catch { $cleanupStatus.app_clear = $false; Record-CleanupError -Name "app_clear" -ErrorRecord $_ }
    }
    if ($nativePasswordFile) {
        try {
            & $adb -s $Serial shell rm -f $nativePasswordFile 2>&1 | Out-Null
            if ($LASTEXITCODE -ne 0) { throw "adb native password file removal exit $LASTEXITCODE" }
            Assert-DevicePathAbsent -RemotePath $nativePasswordFile
        } catch { $cleanupStatus.native_password_file = $false; Record-CleanupError -Name "native_password_file" -ErrorRecord $_ }
    }
    if ($nativePasswordInputScript) {
        try {
            & $adb -s $Serial shell rm -f $nativePasswordInputScript 2>&1 | Out-Null
            if ($LASTEXITCODE -ne 0) { throw "adb native password input script removal exit $LASTEXITCODE" }
            Assert-DevicePathAbsent -RemotePath $nativePasswordInputScript
        } catch { $cleanupStatus.native_password_script = $false; Record-CleanupError -Name "native_password_script" -ErrorRecord $_ }
    }
    if ($galleryPushed -and $remoteGalleryPath) {
        try {
            & $adb -s $Serial shell rm -f $remoteGalleryPath 2>&1 | Out-Null
            if ($LASTEXITCODE -ne 0) { throw "adb gallery media removal exit $LASTEXITCODE" }
            Assert-DevicePathAbsent -RemotePath $remoteGalleryPath
        } catch { $cleanupStatus.gallery_file = $false; Record-CleanupError -Name "gallery_file" -ErrorRecord $_ }
    }
    if ($reverseAdded) {
        try {
            & $adb -s $Serial reverse --remove tcp:443 2>&1 | Out-Null
            if ($LASTEXITCODE -ne 0) { throw "adb reverse remove exit $LASTEXITCODE" }
        } catch { $cleanupStatus.reverse = $false; Record-CleanupError -Name "reverse" -ErrorRecord $_ }
    }
    if ($certAdded -and $remoteCert) {
        try {
            & $adb -s $Serial shell rm -f $remoteCert 2>&1 | Out-Null
            if ($LASTEXITCODE -ne 0) { throw "adb remote certificate removal exit $LASTEXITCODE" }
            Assert-DevicePathAbsent -RemotePath $remoteCert
        } catch { $cleanupStatus.remote_cert = $false; Record-CleanupError -Name "remote_cert" -ErrorRecord $_ }
    }
    if ($serverProcess) {
        try {
            if (-not $serverProcess.HasExited) { $serverProcess.Kill($true); $serverProcess.WaitForExit(5000) | Out-Null }
            if (-not $serverProcess.HasExited) { throw "backend process did not exit within 5 seconds" }
        } catch { $cleanupStatus.backend_process = $false; Record-CleanupError -Name "backend_process" -ErrorRecord $_ }
        try { $serverProcess.Dispose() } catch { $cleanupStatus.backend_process = $false; Record-CleanupError -Name "backend_dispose" -ErrorRecord $_ }
    }
    if ($proxyProcess) {
        try {
            if (-not $proxyProcess.HasExited) { $proxyProcess.Kill($true); $proxyProcess.WaitForExit(5000) | Out-Null }
            if (-not $proxyProcess.HasExited) { throw "HTTPS proxy process did not exit within 5 seconds" }
        } catch { $cleanupStatus.proxy_process = $false; Record-CleanupError -Name "proxy_process" -ErrorRecord $_ }
        try { $proxyProcess.Dispose() } catch { $cleanupStatus.proxy_process = $false; Record-CleanupError -Name "proxy_dispose" -ErrorRecord $_ }
    }
    if ($KeepArtifacts) {
        # 保留目录是主动取证选项，逐项状态必须反映未清理而非误报成功。
        $cleanupStatus.temp_root = $false
        Write-Output "temporary_https_artifacts=$tempRoot"
        Write-Output "temporary_https_cleanup=False (KeepArtifacts)"
    }
    else {
        try {
            if (Test-Path -LiteralPath $tempRoot) {
                Remove-Item -LiteralPath $tempRoot -Recurse -Force -ErrorAction Stop
                if (Test-Path -LiteralPath $tempRoot) { throw "temporary HTTPS root still exists" }
            }
        } catch {
            $cleanupStatus.temp_root = $false
            Record-CleanupError -Name "temp_root" -ErrorRecord $_
        }
        Write-Output "temporary_https_cleanup=$($cleanupStatus.temp_root)"
    }
    $cleanupFailures = @($cleanupStatus.GetEnumerator() | Where-Object { $_.Value -ne $true })
    if ($KeepArtifacts) { $cleanupFailures = @($cleanupFailures | Where-Object { $_.Key -ne "temp_root" }) }
    $cleanupOk = $cleanupFailures.Count -eq 0
    Write-Output "cleanup_ok=$cleanupOk"
    foreach ($entry in $cleanupStatus.GetEnumerator()) { Write-Output "cleanup_$($entry.Key)=$($entry.Value)" }
    if ($cleanupErrors.Count -gt 0) { Write-Output "cleanup_errors=$($cleanupErrors -join '|')" }
    if (-not $cleanupOk -and $null -eq $mainError) { throw "temporary HTTPS cleanup failed" }
}
