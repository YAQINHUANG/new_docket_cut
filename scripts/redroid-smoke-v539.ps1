param(
    [string]$Serial = "192.168.192.159:5554",
    [string]$BaseUrl = "http://192.168.192.24:8080"
)

$ErrorActionPreference = "Stop"
$repo = Split-Path -Parent $PSScriptRoot
$apk = Join-Path $repo "android/app/build/outputs/apk/debug/app-debug.apk"
$serverJob = $null

function Invoke-Adb {
    param([string[]]$Arguments)
    $output = & adb -s $Serial @Arguments 2>&1
    [pscustomobject]@{
        Output = @($output)
        ExitCode = $LASTEXITCODE
    }
}

function Get-UiXml {
    $output = & adb -s $Serial exec-out uiautomator dump /dev/tty 2>&1
    if ($LASTEXITCODE -ne 0) { return "" }
    return ($output -join "")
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

function Clear-Input {
    param([int[]]$Center)
    [void](Invoke-Adb @("shell", "input", "tap", "$($Center[0])", "$($Center[1])"))
    [void](Invoke-Adb @("shell", "input", "keyevent", "123"))
    for ($i = 1; $i -le 64; $i++) {
        [void](Invoke-Adb @("shell", "input", "keyevent", "67"))
    }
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
    $editMatches = [regex]::Matches($xml, 'class="android.widget.EditText"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"')
    $loginMatch = [regex]::Match($xml, 'text="登录"[^>]*class="android.widget.Button"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"')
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
    $editMatches = [regex]::Matches($afterUser, 'class="android.widget.EditText"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"')
    if ($editMatches.Count -lt 2) {
        return [pscustomobject]@{ Attempted = $true; Ready = $false; Detail = "输入用户名后未找到密码框" }
    }
    $passCenter = Get-BoundsCenter $editMatches[$editMatches.Count - 1]
    Clear-Input $passCenter
    [void](Invoke-Adb @("shell", "input", "text", $Password))
    # X Browser 的 ADB 坐标点击在键盘滚动后可能命中浏览器层，密码框 Enter 更稳定。
    [void](Invoke-Adb @("shell", "input", "keyevent", "66"))
    $after = Wait-Ui -Pattern "项目|新项目名|退出" -Polls 8
    return [pscustomobject]@{
        Attempted = $true
        Ready = $after.Ready
        Detail = if ($after.Ready) { "登录后项目页可见" } else { "登录后项目页未出现" }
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
    $firstUi = Wait-Ui -Pattern $AddressPattern
    if ($firstUi.Xml -match "btn_ok|我已了解") {
        $dismiss = Invoke-Adb @("shell", "input", "tap", "360", "1058")
    }
    $nav = Invoke-Adb @("shell", "am", "start", "-W", "-a", "android.intent.action.VIEW", "-d", $Url, "-p", $Package)
    $page = Wait-Ui -Pattern "手机视频编辑器|后端地址设置|网络错误|登录" -Polls 8
    if (-not $firstUi.Ready) {
        return [pscustomobject]@{
            Name = $Name
            StopExit = $stop.ExitCode
            StartExit = $start.ExitCode
            AddressReady = $false
            NavigationExit = $nav.ExitCode
            PageReady = $page.Ready
            Detail = "地址栏未出现"
        }
    }
    return [pscustomobject]@{
        Name = $Name
        StopExit = $stop.ExitCode
        StartExit = $start.ExitCode
        AddressReady = $firstUi.Ready
        PageReady = $page.Ready
        NavigationExit = $nav.ExitCode
        Detail = if ($page.Ready) { "当前 PWA 页面文本可见" } else { "页面文本未出现" }
    }
}

try {
    $serverJob = Start-Job -ScriptBlock {
        param($path)
        Set-Location -LiteralPath $path
        & go.exe run ./cmd/server
    } -ArgumentList $repo

    $healthReady = $false
    for ($i = 1; $i -le 60; $i++) {
        try {
            $health = Invoke-WebRequest -Uri "http://127.0.0.1:8080/health" -UseBasicParsing -TimeoutSec 1
            if ([int]$health.StatusCode -eq 200) {
                $healthReady = $true
                $healthPoll = $i
                break
            }
        } catch {}
        Start-Sleep -Milliseconds 500
    }

    $apkHash = Get-FileHash -Algorithm SHA256 -LiteralPath $apk
    $install = Invoke-Adb @("install", "-r", $apk)
    $hostProbe = Invoke-Adb @("shell", "toybox", "nc", "-w", "3", "192.168.192.24", "8080")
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
    "redroid_base_url=$BaseUrl"
    "redroid_host_tcp_probe_exit=$($hostProbe.ExitCode)"
    "apk_install_exit=$($install.ExitCode)"
    "apk_bytes=$((Get-Item -LiteralPath $apk).Length)"
    "apk_sha256=$($apkHash.Hash)"
    "app_start_exit=$($appStart.ExitCode)"
    "app_webview_ui_ready=$($appUi.Ready)"
    "webview_summary=$((($webview.Output | Select-String -Pattern 'Current WebView package').Line -join ' ').Trim())"
    "app_top_activity=$((($top.Output | Select-String -Pattern 'topResumedActivity=' | Select-Object -First 1).Line).Trim())"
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
    if ($loginFailed) { exit 4 }
}
finally {
    if ($null -ne $serverJob) {
        Stop-Job -Id $serverJob.Id -ErrorAction SilentlyContinue
        Remove-Job -Id $serverJob.Id -Force -ErrorAction SilentlyContinue
    }
}
