param(
    [string]$ScriptPath = (Join-Path $PSScriptRoot "smb-acceptance-v539.ps1")
)

$ErrorActionPreference = "Stop"
if (-not (Test-Path -LiteralPath $ScriptPath -PathType Leaf)) {
    throw "SMB acceptance harness not found: $ScriptPath"
}

$content = Get-Content -LiteralPath $ScriptPath -Raw
$required = @(
    '[int]$ExternalCommandTimeoutSeconds = 300',
    'function Invoke-ExternalCommand',
    '$process.Kill($true)',
    'function Assert-PathAbsent',
    'ExternalCommandTimeoutSeconds must be between 1 and 3600',
    'smb_cleanup_temp_root=',
    'smb_external_import_read_cancellation=NOT_RUN',
    'smb_external_stat_cancellation=NOT_RUN',
    'smb_external_large_file_latency=NOT_RUN',
    'smb_external_source_mutation=NOT_RUN',
    'smb_external_abnormal_lifecycle=NOT_RUN'
)
$missing = @($required | Where-Object { $content -notmatch [regex]::Escape($_) })
if ($missing.Count -gt 0) {
    throw "RED SMB acceptance contract missing: $($missing -join ', ')"
}

$tokens = $null
$parseErrors = $null
$ast = [System.Management.Automation.Language.Parser]::ParseFile($ScriptPath, [ref]$tokens, [ref]$parseErrors)
if ($parseErrors.Count -gt 0) {
    throw "SMB acceptance harness parse failed: $($parseErrors -join '; ')"
}
$functionAst = $ast.Find({
    param($node)
    $node -is [System.Management.Automation.Language.FunctionDefinitionAst] -and $node.Name -eq "Invoke-ExternalCommand"
}, $true)
if ($null -eq $functionAst) {
    throw "Invoke-ExternalCommand function AST not found"
}
$cleanupFunctionAst = $ast.Find({
    param($node)
    $node -is [System.Management.Automation.Language.FunctionDefinitionAst] -and $node.Name -eq "Assert-PathAbsent"
}, $true)
if ($null -eq $cleanupFunctionAst) {
    throw "Assert-PathAbsent function AST not found"
}

$repo = (Get-Location).Path
. ([scriptblock]::Create($functionAst.Extent.Text))
. ([scriptblock]::Create($cleanupFunctionAst.Extent.Text))
$timeoutResult = Invoke-ExternalCommand -FilePath "pwsh" -Arguments @("-NoProfile", "-Command", "Start-Sleep -Seconds 5") -WorkingDirectory $repo -TimeoutSec 1
if (-not $timeoutResult.TimedOut -or $timeoutResult.ExitCode -ne -1) {
    throw "external command timeout behavior failed"
}
$successResult = Invoke-ExternalCommand -FilePath "pwsh" -Arguments @("-NoProfile", "-Command", "Write-Output smb-contract-ok") -WorkingDirectory $repo -TimeoutSec 10
if ($successResult.TimedOut -or $successResult.ExitCode -ne 0 -or ($successResult.Output -notcontains "smb-contract-ok")) {
    throw "external command success behavior failed"
}

$cleanupPath = Join-Path ([IO.Path]::GetTempPath()) ("smb-contract-" + [guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $cleanupPath -Force | Out-Null
Remove-Item -LiteralPath $cleanupPath -Recurse -Force
Assert-PathAbsent -Path $cleanupPath

& pwsh -NoProfile -File $ScriptPath -SourcePath "\\invalid\missing.mp4" -ExternalCommandTimeoutSeconds 0 *> $null
if ($LASTEXITCODE -eq 0) {
    throw "invalid external command timeout did not fail fast"
}

Write-Output "smb_acceptance_contract=PASS"
