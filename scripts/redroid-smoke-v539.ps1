param(
    [string]$Serial = "192.168.192.159:5554",
    [string]$BaseUrl = "http://192.168.192.24:8080",
    [string]$HealthUrl = "http://127.0.0.1:8080",
    [int]$ServicePort = 8080
)

$ErrorActionPreference = "Stop"
$repo = Split-Path -Parent $PSScriptRoot
$webDir = Join-Path $repo "web"
$apk = Join-Path $repo "android/app/build/outputs/apk/debug/app-debug.apk"
$serverProcess = $null
$smokeEnvironment = $null
$cleanupOk = $true
$script:requestedExitCode = 1
$script:passwordCleanupOk = $true

function Invoke-ExternalWithTimeout {
    param(
        [Parameter(Mandatory)][string]$FilePath,
        [string[]]$Arguments = @(),
        [string]$WorkingDirectory = $repo,
        [int]$TimeoutSec = 30,
        [AllowNull()][string]$StandardInput = $null,
        [hashtable]$Environment = @{}
    )
    $startInfo = [System.Diagnostics.ProcessStartInfo]::new()
    $startInfo.FileName = $FilePath
    $startInfo.WorkingDirectory = $WorkingDirectory
    $startInfo.UseShellExecute = $false
    $startInfo.RedirectStandardOutput = $true
    $startInfo.RedirectStandardError = $true
    $startInfo.RedirectStandardInput = $null -ne $StandardInput
    foreach ($argument in $Arguments) {
        [void]$startInfo.ArgumentList.Add([string]$argument)
    }
    foreach ($name in $Environment.Keys) {
        $startInfo.Environment[$name] = [string]$Environment[$name]
    }
    $process = [System.Diagnostics.Process]::new()
    $process.StartInfo = $startInfo
    try {
        if (-not $process.Start()) {
            throw "failed to start external command $FilePath"
        }
        $stdoutTask = $process.StandardOutput.ReadToEndAsync()
        $stderrTask = $process.StandardError.ReadToEndAsync()
        if ($null -ne $StandardInput) {
            $process.StandardInput.Write($StandardInput)
            $process.StandardInput.Close()
        }
        if (-not $process.WaitForExit($TimeoutSec * 1000)) {
            try { $process.Kill($true) } catch {}
            [void]$process.WaitForExit(5000)
            try { [void]$stdoutTask.Wait(5000) } catch {}
            try { [void]$stderrTask.Wait(5000) } catch {}
            $timeoutOutput = @("external command timed out after ${TimeoutSec}s: $FilePath")
            if ($stdoutTask.IsCompleted) {
                try { $timeoutOutput += @($stdoutTask.GetAwaiter().GetResult() -split "`r?`n") } catch {}
            }
            if ($stderrTask.IsCompleted) {
                try { $timeoutOutput += @($stderrTask.GetAwaiter().GetResult() -split "`r?`n") } catch {}
            }
            return [pscustomobject]@{
                Output = @($timeoutOutput | Where-Object { -not [string]::IsNullOrWhiteSpace($_) })
                ExitCode = -1
                TimedOut = $true
            }
        }
        $stdout = $stdoutTask.GetAwaiter().GetResult()
        $stderr = $stderrTask.GetAwaiter().GetResult()
        $output = @(
            ($stdout -split "`r?`n")
            ($stderr -split "`r?`n")
        ) | Where-Object { -not [string]::IsNullOrWhiteSpace($_) }
        return [pscustomobject]@{
            Output = @($output)
            ExitCode = $process.ExitCode
            TimedOut = $false
        }
    } finally {
        $process.Dispose()
    }
}

function New-IsolatedServerConfig {
    param(
        [string]$SourceConfig,
        [int]$ServicePort
    )
    if (-not (Test-Path -LiteralPath $SourceConfig)) {
        throw "redroid smoke requires a project config with test auth fields at $SourceConfig"
    }
    $sourceText = Get-Content -LiteralPath $SourceConfig -Raw
    $usernameMatch = [regex]::Match($sourceText, '(?m)^\s+username:\s*"(?<value>[^"]+)"')
    $passwordMatch = [regex]::Match($sourceText, '(?m)^\s+password_hash:\s*"(?<value>[^"]+)"')
    if (-not $usernameMatch.Success -or -not $passwordMatch.Success) {
        throw "redroid smoke source config must contain auth.username and auth.password_hash"
    }
    $root = Join-Path ([System.IO.Path]::GetTempPath()) ("new-docket-cut-redroid-" + [guid]::NewGuid().ToString("N"))
    $dataDir = Join-Path $root "data"
    $mediaDir = Join-Path $root "media"
    New-Item -ItemType Directory -Path $dataDir, $mediaDir -Force | Out-Null
    $dataYaml = $dataDir -replace '\\', '/'
    $mediaYaml = $mediaDir -replace '\\', '/'
    $configPath = Join-Path $root "config.yaml"
    $configText = @"
server:
  addr: ":$ServicePort"
  data_dir: "$dataYaml"
  media_roots:
    - "$mediaYaml"
auth:
  username: "$($usernameMatch.Groups['value'].Value)"
  password_hash: "$($passwordMatch.Groups['value'].Value)"
ffmpeg:
  bin: "ffmpeg"
  ffprobe: "ffprobe"
  vcodec: "libx264"
project:
  default_fps: 30
llm:
  provider: ""
"@
    Set-Content -LiteralPath $configPath -Value $configText -Encoding utf8
    [pscustomobject]@{
        Root = $root
        ConfigPath = $configPath
        DataDir = $dataDir
        MediaDir = $mediaDir
    }
}

function Build-CurrentApk {
    $capCli = Join-Path $webDir "node_modules/.bin/cap.cmd"
    $gradle = Join-Path $repo "android/gradlew.bat"
    if (-not (Test-Path -LiteralPath $capCli)) {
        throw "Capacitor CLI not found at $capCli"
    }
    if (-not (Test-Path -LiteralPath $gradle)) {
        throw "Android Gradle wrapper not found at $gradle"
    }

    $javaHome = $env:V539_JAVA_HOME
    if ([string]::IsNullOrWhiteSpace($javaHome)) { $javaHome = $env:JAVA_HOME }
    if ([string]::IsNullOrWhiteSpace($javaHome)) {
        throw "Java 21+ is required for APK provenance; set V539_JAVA_HOME or JAVA_HOME"
    }
    $javaBin = Join-Path $javaHome "bin/java.exe"
    if (-not (Test-Path -LiteralPath $javaBin)) {
        throw "Java 21+ is required for APK provenance; set V539_JAVA_HOME or JAVA_HOME"
    }
    $javaVersionOutput = @(& $javaBin -version 2>&1)
    $javaVersionText = ($javaVersionOutput -join " ")
    $javaMajor = 0
    if ($javaVersionText -match 'version\s+"(?<major>\d+)') {
        $javaMajor = [int]$Matches.major
    }
    if ($javaMajor -lt 21) {
        throw "Java 21+ is required for APK provenance; detected: $javaVersionText"
    }
    $script:V539JavaVersionText = $javaVersionText
    $env:JAVA_HOME = $javaHome

    $androidSdk = $env:V539_ANDROID_SDK
    if ([string]::IsNullOrWhiteSpace($androidSdk)) { $androidSdk = $env:ANDROID_HOME }
    if ([string]::IsNullOrWhiteSpace($androidSdk)) { $androidSdk = $env:ANDROID_SDK_ROOT }
    if ([string]::IsNullOrWhiteSpace($androidSdk) -or -not (Test-Path -LiteralPath $androidSdk)) {
        throw "Android SDK is required for APK provenance; set V539_ANDROID_SDK, ANDROID_HOME, or ANDROID_SDK_ROOT"
    }
    $env:ANDROID_HOME = $androidSdk
    $env:ANDROID_SDK_ROOT = $androidSdk

    $apkBuildStart = Get-Date
    Push-Location -LiteralPath $repo
    try {
        & $capCli copy android
        if ($LASTEXITCODE -ne 0) {
            throw "current web dist to Android assets copy failed with exit code $LASTEXITCODE"
        }
        Push-Location -LiteralPath (Join-Path $repo "android")
        try {
            & $gradle assembleDebug --no-daemon --rerun-tasks
            if ($LASTEXITCODE -ne 0) {
                throw "current APK build failed with exit code $LASTEXITCODE"
            }
        } finally {
            Pop-Location
        }
    } finally {
        Pop-Location
    }

    if (-not (Test-Path -LiteralPath $apk)) {
        throw "APK build completed without producing $apk"
    }
    $apkItem = Get-Item -LiteralPath $apk
    if ($apkItem.LastWriteTime -lt $apkBuildStart) {
        throw "APK output was not rebuilt after current web dist synchronization"
    }
}

function Build-ControlledServer {
    param([string]$OutputPath)
    $build = Invoke-ExternalWithTimeout -FilePath "go.exe" -Arguments @("build", "-o", $OutputPath, "./cmd/server") -WorkingDirectory $repo -TimeoutSec 180
    if ($build.TimedOut) {
        throw "controlled service build timed out after 180s"
    }
    if ($build.ExitCode -ne 0) {
        throw "controlled service build failed: $($build.Output -join ' ')"
    }
    if (-not (Test-Path -LiteralPath $OutputPath)) {
        throw "controlled service build produced no executable"
    }
}

function Invoke-Adb {
    param(
        [string[]]$Arguments,
        [int]$TimeoutSec = 30,
        [AllowNull()][string]$StandardInput = $null
    )
    $result = Invoke-ExternalWithTimeout -FilePath "adb.exe" -Arguments (@("-s", $Serial) + $Arguments) -TimeoutSec $TimeoutSec -StandardInput $StandardInput
    $output = @($result.Output)
    if ($result.TimedOut) {
        $output += "adb command timed out after ${TimeoutSec}s"
    }
    [pscustomobject]@{
        Output = $output
        ExitCode = $result.ExitCode
        TimedOut = $result.TimedOut
    }
}

function Connect-AdbTarget {
    $connect = Invoke-ExternalWithTimeout -FilePath "adb.exe" -Arguments @("connect", $Serial) -TimeoutSec 30
    $state = Invoke-Adb @("get-state")
    $stateText = (($state.Output -join " ").Trim())
    [pscustomobject]@{
        ConnectExit = $connect.ExitCode
        ConnectDetail = (($connect.Output -join " ").Trim())
        StateExit = $state.ExitCode
        StateReady = -not $connect.TimedOut -and $connect.ExitCode -eq 0 -and -not $state.TimedOut -and $state.ExitCode -eq 0 -and $stateText -eq "device"
    }
}

function Get-UiXml {
    $result = Invoke-Adb @("exec-out", "uiautomator", "dump", "/dev/tty") -TimeoutSec 15
    if ($result.ExitCode -ne 0 -or $result.TimedOut) { return "" }
    return ($result.Output -join "")
}

function Wait-Ui {
    param(
        [string]$Pattern,
        [int]$Polls = 6
    )
    for ($i = 1; $i -le $Polls; $i++) {
        $xml = Get-UiXml
        if ($xml -match $Pattern) {
            return [pscustomobject]@{ Ready = $true; Poll = $i; Xml = $xml }
        }
        Start-Sleep -Milliseconds 250
    }
    return [pscustomobject]@{ Ready = $false; Poll = $Polls; Xml = (Get-UiXml) }
}

function Get-BoundsCenter {
    param([System.Text.RegularExpressions.Match]$Match)
    $x = ([int]$Match.Groups[1].Value + [int]$Match.Groups[3].Value) / 2
    $y = ([int]$Match.Groups[2].Value + [int]$Match.Groups[4].Value) / 2
    return @([int]$x, [int]$y)
}

function Dismiss-UiPrompt {
    param([int]$Polls = 12)
    for ($i = 1; $i -le $Polls; $i++) {
        $xml = Get-UiXml
        $promptMatch = [regex]::Match($xml, '(?:text="同意"|text="我已了解"|text="继续"|text="暂时不要"|text="跳过")[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"')
        if (-not $promptMatch.Success) {
            return
        }
        $promptCenter = Get-BoundsCenter $promptMatch
        [void](Invoke-Adb @("shell", "input", "tap", "$($promptCenter[0])", "$($promptCenter[1])"))
        Start-Sleep -Milliseconds 300
    }
}

function Clear-Input {
    param([int[]]$Center)
    [void](Invoke-Adb @("shell", "input", "tap", "$($Center[0])", "$($Center[1])"))
    Start-Sleep -Milliseconds 100
    # 独立发送 Ctrl 与 A 不会形成组合键，WebView 会把 A 留在输入框；
    # 使用 input keycombination 先全选，再删除，避免残留用户名导致假登录失败。
    $selectAll = Invoke-Adb @("shell", "input", "keycombination", "113", "29")
    if ($selectAll.ExitCode -ne 0 -or $selectAll.TimedOut) {
        # 旧版 input 不支持组合键时，退回逐字清理，但不再发送裸 A。
        [void](Invoke-Adb @("shell", "input", "keyevent", "123"))
    }
    [void](Invoke-Adb @("shell", "input", "keyevent", "67"))
    [void](Invoke-Adb @("shell", "input", "keyevent", "123"))
    for ($i = 1; $i -le 64; $i++) {
        [void](Invoke-Adb @("shell", "input", "keyevent", "67"))
        Start-Sleep -Milliseconds 35
    }
    Start-Sleep -Milliseconds 100
}

function New-DevicePasswordFile {
    param(
        [Parameter(Mandatory)][string]$Password,
        [Parameter(Mandatory)][string]$PasswordFile
    )
    $write = Invoke-Adb @("shell", "sh", "-c", "cat > $passwordFile") -TimeoutSec 15 -StandardInput $Password
    if ($write.TimedOut -or $write.ExitCode -ne 0) {
        throw "failed to stage runtime password on redroid"
    }
    return $passwordFile
}

function New-DevicePasswordInputScript {
    param([Parameter(Mandatory)][string]$PasswordInputScript)
    # 在设备侧解析密码文件，避免 Windows 参数转发破坏命令替换或暴露密码。
    $scriptContent = @'
#!/system/bin/sh
input text "$(cat "$1" | sed 's/ /%s/g')"
'@
    $write = Invoke-Adb @("shell", "sh", "-c", "cat > $PasswordInputScript") -TimeoutSec 15 -StandardInput $scriptContent
    if ($write.TimedOut -or $write.ExitCode -ne 0) {
        throw "failed to stage runtime password input script on redroid"
    }
    return $PasswordInputScript
}

function Assert-DevicePathAbsent {
    param([Parameter(Mandatory)][string]$RemotePath)
    $result = Invoke-Adb @("shell", "test", "!", "-e", $RemotePath) -TimeoutSec 15
    if ($result.TimedOut -or $result.ExitCode -ne 0) {
        throw "device path still exists after cleanup or existence check failed: $RemotePath"
    }
}

function Remove-DevicePasswordFile {
    param([Parameter(Mandatory)][string]$PasswordFile)
    $result = Invoke-Adb @("shell", "rm", "-f", $PasswordFile) -TimeoutSec 15
    if ($result.TimedOut -or $result.ExitCode -ne 0) {
        throw "failed to remove runtime password from redroid"
    }
    Assert-DevicePathAbsent -RemotePath $PasswordFile
}

function Invoke-LoginIfConfigured {
    param(
        [string]$Password,
        [string]$Username = "admin"
    )
    if ([string]::IsNullOrEmpty($Password)) {
        return [pscustomobject]@{ Attempted = $false; Ready = $false; Detail = "未提供运行时测试密码" }
    }
    $xml = Get-UiXml
    if ($xml -match 'text="退出"') {
        $logoutMatch = [regex]::Match($xml, 'text="退出"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"')
        if ($logoutMatch.Success) {
            $logoutCenter = Get-BoundsCenter $logoutMatch
            [void](Invoke-Adb @("shell", "input", "tap", "$($logoutCenter[0])", "$($logoutCenter[1])"))
            $loginPage = Wait-Ui -Pattern "登录|后端地址设置" -Polls 8
            $xml = $loginPage.Xml
        }
    }
    $editMatches = [regex]::Matches($xml, '<node(?=[^>]*class="android\.widget\.EditText")(?=[^>]*bounds="\[\d+,\d+\]\[\d+,\d+\]")[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"[^>]*>')
    $loginMatch = [regex]::Match($xml, '<node(?=[^>]*text="登录")(?=[^>]*class="android\.widget\.Button")(?=[^>]*bounds="\[\d+,\d+\]\[\d+,\d+\]")[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"[^>]*>')
    if ($editMatches.Count -lt 2 -or -not $loginMatch.Success) {
        return [pscustomobject]@{ Attempted = $true; Ready = $false; Detail = "未找到登录输入框或按钮" }
    }
    $userIndex = 0
    $passIndex = 1
    if ($editMatches.Count -ge 3 -and $xml -match "后端地址设置") {
        $userIndex = $editMatches.Count - 2
        $passIndex = $editMatches.Count - 1
    }
    $userCenter = Get-BoundsCenter $editMatches[$userIndex]
    Clear-Input $userCenter
    [void](Invoke-Adb @("shell", "input", "text", $Username))
    [void](Invoke-Adb @("shell", "input", "keyevent", "4"))

    # 键盘弹出会触发 WebView 滚动，收起键盘后必须重新测量控件坐标。
    $afterUser = Get-UiXml
    $editMatches = [regex]::Matches($afterUser, '<node(?=[^>]*class="android\.widget\.EditText")(?=[^>]*bounds="\[\d+,\d+\]\[\d+,\d+\]")[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"[^>]*>')
    if ($editMatches.Count -lt 2) {
        return [pscustomobject]@{ Attempted = $true; Ready = $false; Detail = "输入用户名后未找到密码框" }
    }
    $passCenter = Get-BoundsCenter $editMatches[$editMatches.Count - 1]
    Clear-Input $passCenter
    $passwordFile = "/data/local/tmp/new-docket-cut-redroid-password-$([guid]::NewGuid().ToString('N'))"
    $passwordInputScript = "/data/local/tmp/new-docket-cut-redroid-password-input-$([guid]::NewGuid().ToString('N')).sh"
    try {
        [void](New-DevicePasswordFile -Password $Password -PasswordFile $passwordFile)
        [void](New-DevicePasswordInputScript -PasswordInputScript $passwordInputScript)
        # 密码通过 adb stdin 写入临时文件，设备侧脚本只接收随机文件名，不暴露密码。
        $passwordInput = Invoke-Adb @("shell", "sh", $passwordInputScript, $passwordFile) -TimeoutSec 15
        if ($passwordInput.TimedOut -or $passwordInput.ExitCode -ne 0) {
            return [pscustomobject]@{ Attempted = $true; Ready = $false; Detail = "密码输入命令失败" }
        }
        # X Browser 的 ADB 坐标点击在键盘滚动后可能命中浏览器层，密码框 Enter 更稳定。
        [void](Invoke-Adb @("shell", "input", "keyevent", "66"))
        $after = Wait-Ui -Pattern "项目|新项目名|退出" -Polls 8
        return [pscustomobject]@{
            Attempted = $true
            Ready = $after.Ready
            Detail = if ($after.Ready) { "登录后项目页可见" } else { "登录后项目页未出现" }
        }
    } finally {
        if ($null -ne $passwordInputScript) {
            try {
                Remove-DevicePasswordFile -PasswordFile $passwordInputScript
            } catch {
                $script:passwordCleanupOk = $false
            }
        }
        if ($null -ne $passwordFile) {
            try {
                Remove-DevicePasswordFile -PasswordFile $passwordFile
            } catch {
                $script:passwordCleanupOk = $false
            }
        }
    }
}

function Start-BrowserCheck {
    param(
        [string]$Name,
        [string]$Package,
        [string]$Activity,
        [string]$AddressPattern,
        [string]$Url
    )

    $stop = Invoke-Adb @("shell", "am", "force-stop", $Package)
    $start = Invoke-Adb @("shell", "am", "start", "-W", "-n", "$Package/$Activity")
    [void](Dismiss-UiPrompt)
    $firstUi = Wait-Ui -Pattern $AddressPattern
    [void](Dismiss-UiPrompt)
    $nav = Invoke-Adb @("shell", "am", "start", "-W", "-a", "android.intent.action.VIEW", "-d", $Url, "-p", $Package)
    $page = Wait-Ui -Pattern "手机视频编辑器|后端地址设置|登录" -Polls 8
    $networkError = $page.Xml -match "网络错误"
    $pageReady = $page.Ready -and -not $networkError
    if (-not $firstUi.Ready) {
        return [pscustomobject]@{
            Name = $Name
            StopExit = $stop.ExitCode
            StartExit = $start.ExitCode
            AddressReady = $false
            NavigationExit = $nav.ExitCode
            PageReady = $pageReady
            Detail = if ($networkError) { "检测到网络错误页面" } else { "地址栏未出现" }
        }
    }
    return [pscustomobject]@{
        Name = $Name
        StopExit = $stop.ExitCode
        StartExit = $start.ExitCode
        AddressReady = $firstUi.Ready
        PageReady = $pageReady
        NavigationExit = $nav.ExitCode
        Detail = if ($networkError) { "检测到网络错误页面" } elseif ($pageReady) { "当前 PWA 页面文本可见" } else { "页面文本未出现" }
    }
}

try {
	if ($Serial -notmatch '^(?<host>[^:]+):(?<port>\d+)$') {
		throw "Serial must use host:5554 format"
	}
	$serialPort = [int]$Matches.port
	if ($serialPort -ne 5554) {
		throw "redroid smoke requires ADB port 5554"
	}
	if ($ServicePort -lt 1 -or $ServicePort -gt 65535) {
		throw "ServicePort must be between 1 and 65535"
	}
	try {
		$baseUri = [Uri]::new($BaseUrl)
		$healthBaseUri = [Uri]::new($HealthUrl)
	} catch {
		throw "BaseUrl and HealthUrl must be absolute HTTP(S) URLs"
	}
	if (-not $baseUri.IsAbsoluteUri -or $baseUri.Scheme -ne "http" -or [string]::IsNullOrWhiteSpace($baseUri.Host)) {
		throw "BaseUrl must be an absolute HTTP URL with a host"
	}
	if (-not $healthBaseUri.IsAbsoluteUri -or $healthBaseUri.Scheme -ne "http" -or [string]::IsNullOrWhiteSpace($healthBaseUri.Host)) {
		throw "HealthUrl must be an absolute HTTP URL with a host"
	}
	if ($baseUri.UserInfo -or $baseUri.Query -or $baseUri.Fragment -or $baseUri.AbsolutePath -notin @("", "/")) {
		throw "BaseUrl must not contain userinfo, query, fragment, or a path"
	}
	if ($healthBaseUri.UserInfo -or $healthBaseUri.Query -or $healthBaseUri.Fragment -or $healthBaseUri.AbsolutePath -notin @("", "/")) {
		throw "HealthUrl must not contain userinfo, query, fragment, or a path"
	}
	$healthUri = [Uri]::new($healthBaseUri, "/health")
	if ($baseUri.Port -ne $ServicePort) {
		throw "BaseUrl port must match ServicePort $ServicePort"
	}
	if ($healthBaseUri.Port -ne $ServicePort) {
		throw "HealthUrl port must match ServicePort $ServicePort"
	}
	$occupied = @(Get-NetTCPConnection -LocalPort $ServicePort -State Listen -ErrorAction SilentlyContinue)
	if ($occupied.Count -gt 0) {
		throw "redroid smoke refuses an existing listener on port $ServicePort; stop it before starting the controlled service"
	}
	$smokeEnvironment = New-IsolatedServerConfig -SourceConfig (Join-Path $repo "config.yaml") -ServicePort $ServicePort
	$adbConnection = Connect-AdbTarget
	if (-not $adbConnection.StateReady) {
		throw "redroid ADB target is not ready: connect_exit=$($adbConnection.ConnectExit), state_exit=$($adbConnection.StateExit), detail=$($adbConnection.ConnectDetail)"
	}
	Push-Location -LiteralPath $webDir
	try {
		& npm.cmd run build
		if ($LASTEXITCODE -ne 0) {
			throw "current web build failed with exit code $LASTEXITCODE"
		}
	} finally {
		Pop-Location
	}
	Build-CurrentApk

	$serverExecutable = Join-Path $smokeEnvironment.Root "server.exe"
	Build-ControlledServer -OutputPath $serverExecutable
	$serverStdoutPath = Join-Path $smokeEnvironment.Root "server.stdout.log"
	$serverStderrPath = Join-Path $smokeEnvironment.Root "server.stderr.log"
	$serverProcess = Start-Process -FilePath $serverExecutable -WorkingDirectory $repo -Environment @{ CONFIG = $smokeEnvironment.ConfigPath } -RedirectStandardOutput $serverStdoutPath -RedirectStandardError $serverStderrPath -PassThru -WindowStyle Hidden

    $healthReady = $false
    for ($i = 1; $i -le 60; $i++) {
        if ($serverProcess.HasExited) {
            $serverOutput = @()
            if (Test-Path -LiteralPath $serverStdoutPath) { $serverOutput += Get-Content -LiteralPath $serverStdoutPath -Raw }
            if (Test-Path -LiteralPath $serverStderrPath) { $serverOutput += Get-Content -LiteralPath $serverStderrPath -Raw }
            throw "controlled service exited before health check: $($serverOutput -join ' ')"
        }
        try {
			$health = Invoke-WebRequest -Uri $healthUri -UseBasicParsing -TimeoutSec 1
            if ([int]$health.StatusCode -eq 200) {
                $healthReady = $true
                $healthPoll = $i
                break
            }
		} catch {}
		Start-Sleep -Milliseconds 500
	}
	if (-not $healthReady) {
		$serverOutput = @()
		if (Test-Path -LiteralPath $serverStdoutPath) { $serverOutput += Get-Content -LiteralPath $serverStdoutPath -Raw }
		if (Test-Path -LiteralPath $serverStderrPath) { $serverOutput += Get-Content -LiteralPath $serverStderrPath -Raw }
		throw "controlled service health check failed; output: $($serverOutput -join ' ')"
	}

    $apkHash = Get-FileHash -Algorithm SHA256 -LiteralPath $apk
    $install = Invoke-Adb @("install", "-r", $apk)
	$hostProbe = Invoke-Adb @("shell", "toybox", "nc", "-w", "3", $baseUri.Host, "$($baseUri.Port)")
    $webview = Invoke-Adb @("shell", "dumpsys", "webviewupdate")
    $appStart = Invoke-Adb @("shell", "am", "start", "-W", "-n", "com.newdocketcut.app/.MainActivity")
    $appUi = Wait-Ui -Pattern 'package="com.newdocketcut.app".*android.webkit.WebView|手机视频编辑器'
    $top = Invoke-Adb @("shell", "dumpsys", "activity", "activities")

    $browserResults = @(
        Start-BrowserCheck -Name "Firefox" -Package "org.mozilla.firefox" -Activity "org.mozilla.fenix.IntentReceiverActivity" -AddressPattern "ADDRESSBAR_URL_BOX|搜索或输入网址" -Url $BaseUrl
        Start-BrowserCheck -Name "X Browser" -Package "com.mmbox.xbrowser.pro" -Activity "com.mmbox.xbrowser.BrowserActivity" -AddressPattern "地址|搜索|URL|网址|输入" -Url $BaseUrl
    )
    $runtimePassword = [Environment]::GetEnvironmentVariable("REDROID_TEST_PASSWORD")
    $runtimeUsername = [Environment]::GetEnvironmentVariable("REDROID_TEST_USERNAME")
    if ([string]::IsNullOrEmpty($runtimeUsername)) { $runtimeUsername = "admin" }
    $loginResults = @()
    $loginFailed = $false
    if ($browserResults.Count -gt 0) {
        $loginResults += Invoke-LoginIfConfigured -Username $runtimeUsername -Password $runtimePassword
        $loginFailed = $loginResults.Count -gt 0 -and $loginResults[0].Attempted -and -not $loginResults[0].Ready
    }
	"server_health_ready=$healthReady"
	"server_health_poll=$healthPoll"
	"redroid_service_port=$ServicePort"
	"redroid_health_url=$HealthUrl"
	"redroid_config_isolated=True"
	"adb_connect_exit=$($adbConnection.ConnectExit)"
	"adb_state_ready=$($adbConnection.StateReady)"
	"adb_connect_detail=$($adbConnection.ConnectDetail)"
	"redroid_base_url=$BaseUrl"
	"java_version=$script:V539JavaVersionText"
	"apk_build_provenance=web/dist build -> cap copy android -> assembleDebug --rerun-tasks"
	"redroid_host_tcp_probe_exit=$($hostProbe.ExitCode)"
    "apk_install_exit=$($install.ExitCode)"
    "apk_bytes=$((Get-Item -LiteralPath $apk).Length)"
    "apk_sha256=$($apkHash.Hash)"
	"app_start_exit=$($appStart.ExitCode)"
	"app_webview_ui_ready=$($appUi.Ready)"
	"webview_summary=$((($webview.Output | Select-String -Pattern 'Current WebView package').Line -join ' ').Trim())"
	$topActivityLine = $top.Output | Select-String -Pattern 'topResumedActivity=' | Select-Object -First 1
	$topActivity = if ($null -ne $topActivityLine) { $topActivityLine.Line.Trim() } else { "" }
	"app_top_activity=$topActivity"
    $browserResults | ForEach-Object {
        "browser_$($_.Name -replace ' ', '_')_start_exit=$($_.StartExit)"
        "browser_$($_.Name -replace ' ', '_')_address_ready=$($_.AddressReady)"
        "browser_$($_.Name -replace ' ', '_')_navigation_exit=$($_.NavigationExit)"
        "browser_$($_.Name -replace ' ', '_')_page_ready=$($_.PageReady)"
        "browser_$($_.Name -replace ' ', '_')_detail=$($_.Detail)"
    }
	$loginResults | ForEach-Object {
		"browser_login_attempted=$($_.Attempted)"
		"browser_login_ready=$($_.Ready)"
		"browser_login_detail=$($_.Detail)"
	}

	$failures = [System.Collections.Generic.List[string]]::new()
	if (-not $healthReady) { $failures.Add("server health check failed") }
	if ($hostProbe.ExitCode -ne 0) { $failures.Add("redroid host TCP probe exit=$($hostProbe.ExitCode)") }
	if ($install.ExitCode -ne 0) { $failures.Add("APK install exit=$($install.ExitCode)") }
	if ($appStart.ExitCode -ne 0) { $failures.Add("App start exit=$($appStart.ExitCode)") }
	if (-not $appUi.Ready) { $failures.Add("APK WebView UI was not ready") }
	# topActivity 是当前原生启动证据；查询失败或无 topResumedActivity 时不得继续报告成功。
	if ($top.ExitCode -ne 0) { $failures.Add("topActivity query failed exit=$($top.ExitCode)") }
	if ($null -eq $topActivityLine) { $failures.Add("topActivity query returned no topResumedActivity") }
	foreach ($browser in $browserResults) {
		if ($browser.StopExit -ne 0) { $failures.Add("$($browser.Name) force-stop exit=$($browser.StopExit)") }
		if ($browser.StartExit -ne 0) { $failures.Add("$($browser.Name) start exit=$($browser.StartExit)") }
        if (-not $browser.AddressReady -and -not $browser.PageReady) { $failures.Add("$($browser.Name) address bar and page were not ready") }
		if ($browser.NavigationExit -ne 0) { $failures.Add("$($browser.Name) navigation exit=$($browser.NavigationExit)") }
		if (-not $browser.PageReady) { $failures.Add("$($browser.Name) PWA page was not ready") }
	}
	if ($loginFailed) { $failures.Add("runtime login did not reach the project page") }
	if ($failures.Count -gt 0) {
		$failures | ForEach-Object { "redroid_failure=$_" }
		$script:requestedExitCode = 5
		exit 5
	}
	$script:requestedExitCode = 0
}
finally {
	if ($null -ne $serverProcess) {
		try {
			if (-not $serverProcess.HasExited) {
				$serverProcess.Kill($true)
				[void]$serverProcess.WaitForExit(5000)
			}
			if (-not $serverProcess.HasExited) {
				$cleanupOk = $false
			}
		} catch {
			$cleanupOk = $false
		}
		$serverProcess.Dispose()
	}
	if ($null -ne $smokeEnvironment -and (Test-Path -LiteralPath $smokeEnvironment.Root)) {
		try {
			Remove-Item -LiteralPath $smokeEnvironment.Root -Recurse -Force -ErrorAction Stop
		} catch {
			$cleanupOk = $false
			"redroid_cleanup_error=temporary environment removal failed"
		}
	}
	if ($null -ne $smokeEnvironment -and (Test-Path -LiteralPath $smokeEnvironment.Root)) {
		$cleanupOk = $false
		"redroid_cleanup_error=temporary environment still exists"
	}
	if (-not $script:passwordCleanupOk) {
		$cleanupOk = $false
		"redroid_password_cleanup_ok=False"
	} else {
		"redroid_password_cleanup_ok=True"
	}
	"redroid_cleanup_ok=$cleanupOk"
	if (-not $cleanupOk) {
		if ($script:requestedExitCode -eq 0) { exit 6 }
	}
}
