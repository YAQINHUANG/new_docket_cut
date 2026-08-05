param(
    [Parameter(Mandatory = $true)]
    [string]$SourcePath,
    [string]$ConfigPath = ".\config.yaml",
    [int]$TimeoutSeconds = 180,
    [int]$ExternalCommandTimeoutSeconds = 300,
    [switch]$KeepArtifacts
)

$ErrorActionPreference = "Stop"

if ($TimeoutSeconds -lt 1 -or $TimeoutSeconds -gt 3600) {
    throw "TimeoutSeconds must be between 1 and 3600"
}
if ($ExternalCommandTimeoutSeconds -lt 1 -or $ExternalCommandTimeoutSeconds -gt 3600) {
    throw "ExternalCommandTimeoutSeconds must be between 1 and 3600"
}

function Reserve-LoopbackPort {
    $listener = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback, 0)
    try {
        $listener.Start()
        return ([Net.IPEndPoint]$listener.LocalEndpoint).Port
    }
    finally {
        $listener.Stop()
    }
}

function Invoke-ExternalCommand {
    param(
        [Parameter(Mandatory = $true)]
        [string]$FilePath,
        [string[]]$Arguments = @(),
        [string]$WorkingDirectory = (Get-Location).Path,
        [int]$TimeoutSec = $ExternalCommandTimeoutSeconds
    )
    if ($TimeoutSec -lt 1 -or $TimeoutSec -gt 3600) {
        throw "external command timeout must be between 1 and 3600 seconds"
    }
    $startInfo = [System.Diagnostics.ProcessStartInfo]::new()
    $startInfo.FileName = $FilePath
    $startInfo.WorkingDirectory = $WorkingDirectory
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
            throw "failed to start external command $FilePath"
        }
        $stdoutTask = $process.StandardOutput.ReadToEndAsync()
        $stderrTask = $process.StandardError.ReadToEndAsync()
        $timedOut = -not $process.WaitForExit($TimeoutSec * 1000)
        if ($timedOut) {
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
    }
    finally {
        $process.Dispose()
    }
}

function Assert-PathAbsent {
    param([Parameter(Mandatory = $true)][string]$Path)
    if (Test-Path -LiteralPath $Path) {
        throw "path still exists after cleanup: $Path"
    }
}

function Invoke-HttpJson {
    param(
        [Microsoft.PowerShell.Commands.WebRequestSession]$Session,
        [string]$Uri,
        [string]$Method,
        [object]$Body
    )
    $params = @{
        UseBasicParsing = $true
        WebSession      = $Session
        Uri             = $Uri
        Method          = $Method
        TimeoutSec      = 30
        ContentType     = "application/json"
    }
    if ($null -ne $Body) {
        $params.Body = ($Body | ConvertTo-Json -Compress)
    }
    return Invoke-WebRequest @params
}

if (-not (Test-Path -LiteralPath $SourcePath -PathType Leaf)) {
    throw "SMB source does not exist or is not a regular file: $SourcePath"
}
if (-not ($SourcePath.StartsWith("\\"))) {
    throw "SourcePath must be a UNC SMB path"
}

$repoRoot = (Get-Location).Path
$sourceItem = Get-Item -LiteralPath $SourcePath
$sourceRoot = Split-Path -Path $SourcePath -Parent
$sourceHash = (Get-FileHash -LiteralPath $SourcePath -Algorithm SHA256).Hash
$sourceProbeResult = Invoke-ExternalCommand -FilePath "ffprobe.exe" -WorkingDirectory $repoRoot -TimeoutSec $ExternalCommandTimeoutSeconds -Arguments @(
    "-v", "error", "-show_entries", "format=duration:stream=codec_name,width,height,r_frame_rate",
    "-of", "default=noprint_wrappers=1", $SourcePath
)
if ($sourceProbeResult.TimedOut -or $sourceProbeResult.ExitCode -ne 0) {
    throw "ffprobe failed for SMB source: $SourcePath"
}
$sourceProbe = $sourceProbeResult.Output
$configText = Get-Content -LiteralPath $ConfigPath -Raw
$usernameMatch = [regex]::Match($configText, 'username:\s*"([^"]+)"')
$passwordHashMatch = [regex]::Match($configText, 'password_hash:\s*"([^"]+)"')
if (-not $usernameMatch.Success -or -not $passwordHashMatch.Success) {
    throw "ConfigPath must contain auth.username and auth.password_hash"
}
$username = $usernameMatch.Groups[1].Value
$password = $env:V539_SMB_TEST_PASSWORD
if ([string]::IsNullOrEmpty($password)) {
    throw "Set V539_SMB_TEST_PASSWORD in the process environment; it is never printed or passed as a command argument"
}

$root = Join-Path ([IO.Path]::GetTempPath()) ("new-docket-cut-smb-" + [guid]::NewGuid().ToString("N"))
$dataDir = Join-Path $root "data"
$runtimeConfig = Join-Path $root "config.yaml"
$serverExe = Join-Path $root "server.exe"
$stdoutPath = Join-Path $root "server.stdout.log"
$stderrPath = Join-Path $root "server.stderr.log"

$oldConfig = $env:CONFIG
$oldTestPassword = $env:V539_SMB_TEST_PASSWORD
$serverProcess = $null
$result = $null
$cleanupOk = $true
try {
    New-Item -ItemType Directory -Path $dataDir -Force | Out-Null
    $port = Reserve-LoopbackPort
    $dataYaml = $dataDir.Replace("\", "/").Replace("'", "''")
    $mediaYaml = $sourceRoot.Replace("'", "''")
    $runtimeYaml = @"
server:
  addr: "127.0.0.1:$port"
  data_dir: '$dataYaml'
  media_roots:
    - '$mediaYaml'
  storage_quota_gb: 0
  min_free_gb: 0
  cleanup_threshold_gb: 0
  disk_alert_threshold_gb: 0
auth:
  username: "$username"
  password_hash: "$($passwordHashMatch.Groups[1].Value)"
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
    Set-Content -LiteralPath $runtimeConfig -Value $runtimeYaml -Encoding utf8

    # 构建阶段也不应继承测试密码；受控服务通过显式空值再次隔离。
    $env:V539_SMB_TEST_PASSWORD = ""
    $goCommand = (Get-Command go.exe -ErrorAction Stop).Source
    $buildResult = Invoke-ExternalCommand -FilePath $goCommand -WorkingDirectory $repoRoot -TimeoutSec $ExternalCommandTimeoutSeconds -Arguments @(
        "build", "-o", $serverExe, ".\cmd\server"
    )
    if ($buildResult.TimedOut -or $buildResult.ExitCode -ne 0) {
        throw "go build server failed"
    }
    $env:CONFIG = $runtimeConfig
    $serverProcess = Start-Process -FilePath $serverExe -WorkingDirectory $repoRoot -Environment @{ CONFIG = $runtimeConfig; V539_SMB_TEST_PASSWORD = "" } -RedirectStandardOutput $stdoutPath -RedirectStandardError $stderrPath -WindowStyle Hidden -PassThru
    $baseUrl = "http://127.0.0.1:$port"
    $healthy = $false
    $healthDeadline = [DateTime]::UtcNow.AddSeconds(60)
    while ([DateTime]::UtcNow -lt $healthDeadline) {
        if ($serverProcess.HasExited) {
            throw "controlled server exited before health check"
        }
        try {
            $health = Invoke-WebRequest -UseBasicParsing -Uri "$baseUrl/health" -TimeoutSec 2
            if ($health.StatusCode -eq 200) {
                $healthy = $true
                break
            }
        }
        catch {
        }
        Start-Sleep -Milliseconds 250
    }
    if (-not $healthy) {
        throw "controlled server health check timed out"
    }

    $session = [Microsoft.PowerShell.Commands.WebRequestSession]::new()
    $login = Invoke-HttpJson -Session $session -Uri "$baseUrl/api/login" -Method "Post" -Body @{ username = $username; password = $password }
    if ($login.StatusCode -ne 200) {
        throw "login failed with HTTP $($login.StatusCode)"
    }
    $projectResponse = Invoke-HttpJson -Session $session -Uri "$baseUrl/api/projects" -Method "Post" -Body @{ name = "SMB acceptance $(Get-Date -Format yyyyMMddHHmmss)" }
    $project = $projectResponse.Content | ConvertFrom-Json
    if (-not $project.id) {
        throw "project response did not contain an id"
    }

    $stopwatch = [Diagnostics.Stopwatch]::StartNew()
    $importResponse = Invoke-HttpJson -Session $session -Uri "$baseUrl/api/projects/$($project.id)/sources/import" -Method "Post" -Body @{ path = $SourcePath }
    $stopwatch.Stop()
    $import = $importResponse.Content | ConvertFrom-Json
    if ($null -eq $import.id) {
        throw "import response did not contain a source id"
    }
    $sourceIdText = [string]$import.id
    if ($sourceIdText -notmatch '^\d+$') {
        throw "import response source id is not an integer"
    }
    try {
        $sourceId = [int64]$sourceIdText
    }
    catch {
        throw "import response source id is not an integer"
    }
    if ($sourceId -le 0) {
        throw "import response source id must be positive"
    }
    $finalStatus = ""
    $terminal = $false
    $deadline = [DateTime]::UtcNow.AddSeconds($TimeoutSeconds)
    while ([DateTime]::UtcNow -lt $deadline) {
        $remainingMilliseconds = [Math]::Floor(($deadline - [DateTime]::UtcNow).TotalMilliseconds)
        if ($remainingMilliseconds -lt 1000) {
            break
        }
        $pollTimeoutSeconds = [Math]::Min(15, [Math]::Max(1, [Math]::Floor($remainingMilliseconds / 1000)))
        $sourcesResponse = Invoke-WebRequest -UseBasicParsing -WebSession $session -Uri "$baseUrl/api/projects/$($project.id)/sources" -TimeoutSec $pollTimeoutSeconds
        $sources = $sourcesResponse.Content | ConvertFrom-Json
        $items = @($sources.sources | Where-Object {
            $candidateIdText = [string]$_.id
            if ($candidateIdText -notmatch '^\d+$') {
                $false
            }
            else {
                try { ([int64]$candidateIdText -eq $sourceId) } catch { $false }
            }
        })
        if ($items.Count -gt 0) {
            $finalStatus = [string]$items[0].status
            if ($finalStatus -in @("ready", "failed", "exists")) {
                $terminal = $true
                break
            }
        }
        $remainingMilliseconds = [Math]::Floor(($deadline - [DateTime]::UtcNow).TotalMilliseconds)
        if ($remainingMilliseconds -gt 0) {
            Start-Sleep -Milliseconds ([Math]::Min(1000, $remainingMilliseconds))
        }
    }

    $result = [ordered]@{
        smb_source                 = $SourcePath
        smb_source_bytes           = $sourceItem.Length
        smb_source_sha256          = $sourceHash
        smb_source_probe           = ($sourceProbe -join "`n")
        server_health_ready        = $healthy
        login_http_status          = $login.StatusCode
        import_http_status         = $importResponse.StatusCode
        import_latency_ms          = $stopwatch.ElapsedMilliseconds
        source_id                  = $sourceId
        final_source_status        = $finalStatus
        import_terminal            = $terminal
        controlled_server_port     = $port
        redroid_or_physical        = "not_applicable"
        evidence_boundary          = "SMB endpoint normal import only; not NAS identity, cancellation under blocked ReadFile, physical device, HTTPS, or performance acceptance"
        external_import_read_cancellation = "NOT_RUN"
        external_stat_cancellation        = "NOT_RUN"
        external_large_file_latency       = "NOT_RUN"
        external_source_mutation          = "NOT_RUN"
        external_abnormal_lifecycle       = "NOT_RUN"
    }
    $result | ConvertTo-Json -Depth 5
    if ($importResponse.StatusCode -ne 202 -or -not $terminal -or $finalStatus -eq "failed") {
        exit 1
    }
}
finally {
    Write-Output "smb_external_command_timeout_seconds=$ExternalCommandTimeoutSeconds"
    Write-Output "smb_evidence_level=SMB_NORMAL_IMPORT_ONLY"
    Write-Output "smb_external_import_read_cancellation=NOT_RUN"
    Write-Output "smb_external_stat_cancellation=NOT_RUN"
    Write-Output "smb_external_large_file_latency=NOT_RUN"
    Write-Output "smb_external_source_mutation=NOT_RUN"
    Write-Output "smb_external_abnormal_lifecycle=NOT_RUN"
    try {
        if ($serverProcess -and -not $serverProcess.HasExited) {
            $serverProcess.Kill($true)
            if (-not $serverProcess.WaitForExit(5000)) {
                throw "controlled server process tree did not exit within 5 seconds"
            }
        }
    }
    catch {
        $cleanupOk = $false
        Write-Warning "SMB acceptance server cleanup failed: $($_.Exception.Message)"
    }
    if ($null -eq $oldConfig) {
        Remove-Item Env:CONFIG -ErrorAction SilentlyContinue
    }
    else {
        $env:CONFIG = $oldConfig
    }
    if ($null -eq $oldTestPassword) {
        Remove-Item Env:V539_SMB_TEST_PASSWORD -ErrorAction SilentlyContinue
    }
    else {
        $env:V539_SMB_TEST_PASSWORD = $oldTestPassword
    }
    $cleanupTempRoot = "NOT_RUN"
    if ($KeepArtifacts) {
        $cleanupTempRoot = "INTENTIONALLY_KEPT"
        Write-Output "smb_acceptance_artifacts=$root"
    }
    else {
        try {
            Remove-Item -LiteralPath $root -Recurse -Force -ErrorAction Stop
            Assert-PathAbsent -Path $root
            $cleanupTempRoot = "True"
        }
        catch {
            $cleanupOk = $false
            Write-Warning "SMB acceptance temporary directory cleanup failed: $($_.Exception.Message)"
        }
    }
    Write-Output "smb_cleanup_temp_root=$cleanupTempRoot"
    if (-not $cleanupOk) {
        exit 1
    }
}
