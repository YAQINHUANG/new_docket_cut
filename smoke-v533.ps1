$ErrorActionPreference = "Continue"
$base = "http://localhost:8080"
$results = @()
$results += "=== v5.33 Docker Smoke Test ==="
$results += "Time: $(Get-Date -Format 'yyyy-MM-dd HH:mm:ss')"
$results += ""

# [1] POST /api/login
$results += "--- [1] POST /api/login admin/admin ---"
try {
  $r1 = Invoke-WebRequest -Uri "$base/api/login" -Method Post -ContentType "application/json" -Body '{"username":"admin","password":"admin"}' -SessionVariable s1 -UseBasicParsing
  $results += "StatusCode: $($r1.StatusCode) Expected: 200"
  if ($r1.StatusCode -eq 200) { $results += "Result: PASS" } else { $results += "Result: FAIL" }
} catch { $results += "Result: FAIL - $_"; $s1 = $null }
$results += ""

# [2] POST /api/projects
$results += "--- [2] POST /api/projects ---"
$pid2 = $null
try {
  $r2 = Invoke-RestMethod -Uri "$base/api/projects" -Method Post -ContentType "application/json" -Body '{"name":"smoke-v533"}' -WebSession $s1
  $pid2 = $r2.id
  $results += "Response: id=$pid2 name=$($r2.name)"
  $results += "Result: PASS"
} catch { $results += "Result: FAIL - $_" }
$results += ""

# [3] POST /api/projects/:id/ai-plans/generate (expect 202)
$results += "--- [3] POST /api/projects/$pid2/ai-plans/generate (expect 202) ---"
$planId = $null
try {
  $r3 = Invoke-RestMethod -Uri "$base/api/projects/$pid2/ai-plans/generate" -Method Post -ContentType "application/json" -Body '{}' -WebSession $s1
  $planId = $r3.id
  $results += "Response: id=$planId status=$($r3.status)"
  if ($r3.status -eq 'generating') { $results += "Result: PASS (status=generating)" } else { $results += "Result: FAIL (status != generating)" }
} catch { $results += "Result: FAIL - $_" }
$results += ""

# [4] GET /api/projects/:id/ai-plans/:pid (status poll)
$results += "--- [4] GET /api/projects/$pid2/ai-plans/$planId (wait 3s) ---"
Start-Sleep -Seconds 3
try {
  $r4 = Invoke-RestMethod -Uri "$base/api/projects/$pid2/ai-plans/$planId" -Method Get -WebSession $s1
  $results += "Response: status=$($r4.status) last_error=$($r4.last_error)"
  $results += "Result: PASS (endpoint reachable)"
} catch { $results += "Result: FAIL - $_" }
$results += ""

# [5] GET /api/projects/:id/ai-plans/:pid headers (Cache-Control)
$results += "--- [5] GET headers (Cache-Control) ---"
try {
  $r5 = Invoke-WebRequest -Uri "$base/api/projects/$pid2/ai-plans/$planId" -Method Get -WebSession $s1 -UseBasicParsing
  $cc = $r5.Headers["Cache-Control"]
  $results += "Cache-Control: $cc"
  if ($cc -match 'no-store|no-cache|must-revalidate') { $results += "Result: PASS" } else { $results += "Result: FAIL" }
} catch { $results += "Result: FAIL - $_" }
$results += ""

# [6] POST /api/storage/cleanup-ai-plans (1st)
$results += "--- [6] POST /api/storage/cleanup-ai-plans (1st) ---"
try {
  $r6 = Invoke-RestMethod -Uri "$base/api/storage/cleanup-ai-plans" -Method Post -ContentType "application/json" -Body '{}' -WebSession $s1
  $results += "Response: deleted=$($r6.deleted)"
  $results += "Result: PASS"
} catch { $results += "Result: FAIL - $_" }
$results += ""

# [7] POST /api/storage/cleanup-ai-plans (2nd, expect deleted=0)
$results += "--- [7] POST /api/storage/cleanup-ai-plans (2nd, expect deleted=0) ---"
try {
  $r7 = Invoke-RestMethod -Uri "$base/api/storage/cleanup-ai-plans" -Method Post -ContentType "application/json" -Body '{}' -WebSession $s1
  $results += "Response: deleted=$($r7.deleted)"
  if ($r7.deleted -eq 0) { $results += "Result: PASS (deleted=0)" } else { $results += "Result: FAIL (deleted != 0)" }
} catch { $results += "Result: FAIL - $_" }
$results += ""

# [8] POST /api/exports/99999/cancel (expect 404)
$results += "--- [8] POST /api/exports/99999/cancel (expect 404) ---"
try {
  Invoke-RestMethod -Uri "$base/api/exports/99999/cancel" -Method Post -WebSession $s1 | Out-Null
  $results += "Result: FAIL - expected 404 but request succeeded"
} catch {
  $sc8 = $_.Exception.Response.StatusCode.value__
  $results += "StatusCode: $sc8 Expected: 404"
  if ($sc8 -eq 404) { $results += "Result: PASS" } else { $results += "Result: FAIL" }
}
$results += ""

# [9] GET /health
$results += "--- [9] GET /health ---"
try {
  $r9 = Invoke-RestMethod -Uri "$base/health" -Method Get
  $results += "Response: ok=$($r9.ok)"
  if ($r9.ok -eq $true) { $results += "Result: PASS" } else { $results += "Result: FAIL" }
} catch { $results += "Result: FAIL - $_" }
$results += ""

# Summary
$results += "==== Smoke Test Summary ===="
$passCount = ($results | Where-Object { $_ -match '^Result: PASS' }).Count
$failCount = ($results | Where-Object { $_ -match '^Result: FAIL' }).Count
$results += "PASS: $passCount / FAIL: $failCount"

# Write report
$reportPath = "docs\test-results-docker-smoke-v533.txt"
$results -join "`r`n" | Out-File -FilePath $reportPath -Encoding utf8
Write-Host "Written to $reportPath"
Write-Host ""
$results | ForEach-Object { Write-Host $_ }
