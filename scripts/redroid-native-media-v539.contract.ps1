param(
    [string]$ScriptPath = (Join-Path $PSScriptRoot "redroid-native-https-v539.ps1")
)

$ErrorActionPreference = "Stop"
if (-not (Test-Path -LiteralPath $ScriptPath -PathType Leaf)) {
    throw "native HTTPS harness not found: $ScriptPath"
}
$content = Get-Content -LiteralPath $ScriptPath -Raw
$required = @(
    '[int]$MediaCommandTimeoutSeconds = 300',
    'function Invoke-MediaCommand',
    'if ($timedOut)',
    '$process.Kill($true)',
    'media_command_timeout_seconds=',
    '$fixtureMedia = Invoke-MediaCommand',
    '$fixtureProbeResult = Invoke-MediaCommand',
    '$galleryMedia = Invoke-MediaCommand',
    '$exportProbeResult = Invoke-MediaCommand',
    "controlled_media_generated=",
    "controlled_gallery_media_generated=",
    "controlled_backend_port=",
    "controlled_proxy_port=",
    "redroid_identity_verified=",
    "Ensure-RedroidAdbRoot",
    'adb root',
    "redroid_adb_root=True",
    "Wait-RedroidLoginForm",
    "native_settings_close_center=650,68",
    "native_login_form_dump_exit=",
    'class="android\.widget\.Button"[^>]*bounds=',
    '$top -ge 250',
    '[Console]::OutputEncoding = $utf8NoBom',
    'native_password_input_attempts=',
    'native_password_focus_wait_ms=500',
    'native_password_file_bytes=',
    'native_password_payload_length=',
    "native_gallery_picker_visible=",
    "native_gallery_selected=",
    "native_gallery_upload_http=",
    "native_gallery_source_status=",
    "native_gallery_source_hash_match=",
    "native_host_import_status=ready",
    "function Get-UiXmlIfAvailable",
    'Get-UiXmlIfAvailable -RemotePath "/sdcard/v539_native_media_tab.xml"',
    'Get-UiXmlIfAvailable -RemotePath "/sdcard/v539_native_media_tab_recovery.xml"',
    'catch {',
    'return ""',
    "native_media_ui_visible=",
    "native_media_tab_recovery=",
    "native_host_append_clip_count=",
    "native_host_export_status=done",
    "controlled_export_bytes=",
    "controlled_export_probe_duration_sec=",
    "redroid_p03_frame_count=",
    "function Get-FrameSampleSeconds",
    "0.####################",
    "[double]::Parse",
    "frame sample timestamp is not strictly increasing",
    "redroid_p03_frame_sampling_method=midpoint_safe_window",
    "redroid_p03_frame_sample_count=",
    "function Get-PercentileValue",
    "linear interpolation",
    "redroid_p03_frame_percentile_method=linear_interpolation",
    "redroid_p03_frame_p95_ms=",
    "redroid_p03_frame_p99_ms=",
    "redroid_p08_fixture_duration_sec=",
    "redroid_p08_export_elapsed_ms=",
    "/api/projects/",
    "sync android",
    "capacitor.plugins.json",
    "@capacitor/camera",
    'if ($createUi -notmatch $projectNamePattern)'
    "projectCreateRequestSeen"
    "projectCreateRequestRecords"
    "native_project_create_request_count="
    "native_project_ui_recovery="
    "RawContentStream"
    "image/"
    '@("shell", "test", "-e", $remoteCert)'
    "remote certificate path is already occupied"
    "Get-RedactedUiExcerpt"
    "[REDACTED]"
    "native_password_input_via_device=True"
    "Write-DeviceFile"
    'tr -d ''\r'' < "$1" | tr -d ''\n'' | sed ''s/ /%s/g'' | xargs -r input text'
    '"shell", "input", "keyevent", "66"'
    "native_password_file"
    "native_password_script"
    "function Assert-DevicePathAbsent"
    'Invoke-Adb @("shell", "test", "!", "-e", $RemotePath)'
    'Assert-DevicePathAbsent -RemotePath $nativePasswordFile'
    'Assert-DevicePathAbsent -RemotePath $nativePasswordInputScript'
    'Assert-DevicePathAbsent -RemotePath $remoteGalleryPath'
    'Assert-DevicePathAbsent -RemotePath $remoteCert'
    '[switch]$RealisticPerformance'
    'fixtureDurationSec'
    'fixtureWidth'
    'fixtureHeight'
    'redroid_p03_profile='
    'redroid_p03_fixture_height='
    'redroid_p03_fixture_fps=30'
    'redroid_p03_fixture_codec=libx264'
    'redroid_p03_fixture_probe_codec='
    'redroid_p03_fixture_probe_width='
    'redroid_p03_fixture_probe_height='
    'redroid_p03_fixture_probe_fps='
    'redroid_p03_fixture_probe_duration_sec='
    'fixtureStream[0].codec_name -ne "h264"'
    'redroid_p08_resolution='
    'redroid_p08_probe_codec='
    'redroid_p08_probe_width='
    'redroid_p08_probe_height='
    'redroid_p08_probe_fps='
    'exportStream[0].codec_name -ne "h264"'
    '$certSubject = "localhost-v539-'
    '-subj "/CN=$certSubject"'
    'redroid_performance_evidence=CONTROLLED_HTTPS_REDROID_SUBSTITUTE'
    'redroid_fixture_source=synthetic_testsrc2_sine'
)
$missing = @($required | Where-Object { $content -notmatch [regex]::Escape($_) })
if ($missing.Count -gt 0) {
    throw "RED native media contract missing: $($missing -join ', ')"
}
$mappings = @(
    '$fixtureDurationSec = if ($RealisticPerformance) { 60 } else { 2 }',
    '$fixtureWidth = if ($RealisticPerformance) { 1920 } else { 320 }',
    '$fixtureHeight = if ($RealisticPerformance) { 1080 } else { 180 }',
    '$exportResolution = if ($RealisticPerformance) { "1080p" } else { "480p" }',
    '$expectedExportHeight = if ($RealisticPerformance) { 1080 } else { 480 }'
)
$missingMappings = @($mappings | Where-Object { $content.IndexOf($_) -lt 0 })
if ($missingMappings.Count -gt 0) {
    throw "RED native media profile mapping missing: $($missingMappings -join ', ')"
}
$chmodIndex = $content.IndexOf('Invoke-Adb @("shell", "chmod", "644", $remoteCert)')
$certAddedIndex = $content.IndexOf('$certAdded = $true')
if ($chmodIndex -lt 0 -or $certAddedIndex -lt 0 -or $certAddedIndex -gt $chmodIndex) {
    throw "RED certificate cleanup contract missing: mark cert as remote before chmod"
}
$galleryFlagIndex = $content.IndexOf('$galleryPushed = $true')
$galleryPushIndex = $content.IndexOf('$galleryPush = & $adb')
if ($galleryFlagIndex -lt 0 -or $galleryPushIndex -lt 0 -or $galleryFlagIndex -gt $galleryPushIndex) {
    throw "RED gallery cleanup contract missing: mark remote path before push"
}
$certPushIndex = $content.IndexOf('$push = & $adb')
if ($certAddedIndex -lt 0 -or $certPushIndex -lt 0 -or $certAddedIndex -gt $certPushIndex) {
    throw "RED certificate cleanup contract missing: mark remote path before push"
}
Write-Output "native_media_contract=PASS"
