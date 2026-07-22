# v5.25 Docker smoke test 9 steps
# Output: docs/test-results-docker-smoke-v525.txt
$ErrorActionPreference = "Continue"
$results = @()
$results += "=== v5.25 Docker Smoke Test ==="
$results += "Time: $(Get-Date -Format 'yyyy-MM-dd HH:mm:ss')"
$results += ""

# Step 1: Login
$results += "--- Step 1: POST /api/login admin/admin ---"
try {
    $body = '{"username":"admin","password":"admin"}'
    $resp = Invoke-WebRequest -Uri http://localhost:8080/api/login -Method Post -Body $body -ContentType "application/json" -SessionVariable s -UseBasicParsing
    $results += "StatusCode: $($resp.StatusCode) Expected: 200"
    if ($resp.StatusCode -eq 200) { $results += "Result: PASS" } else { $results += "Result: FAIL" }
} catch {
    $results += "Result: FAIL - Exception: $_"
    $s = $null
}
$results += ""

# Step 2: Create project
$results += "--- Step 2: POST /api/projects ---"
$projectId = $null
try {
    $createBody = '{"name":"v525_smoke_test"}'
    $createResp = Invoke-RestMethod -Uri http://localhost:8080/api/projects -Method Post -Body $createBody -ContentType "application/json" -WebSession $s
    $projectId = $createResp.id
    $results += "Response: id=$projectId name=$($createResp.name)"
    $results += "Result: PASS"
} catch {
    $results += "Result: FAIL - Exception: $_"
}
$results += ""

# Step 3: Trigger AI plan generation
$results += "--- Step 3: POST /api/projects/$projectId/ai-plans/generate (expect 202) ---"
$planId = $null
try {
    $genResp = Invoke-RestMethod -Uri "http://localhost:8080/api/projects/$projectId/ai-plans/generate" -Method Post -WebSession $s
    $planId = $genResp.id
    $results += "Response: id=$planId status=$($genResp.status)"
    if ($genResp.status -eq 'generating') { $results += "Result: PASS (status=generating)" } else { $results += "Result: FAIL (status != generating)" }
} catch {
    $results += "Result: FAIL - Exception: $_"
}
$results += ""

# Step 4: Poll status
$results += "--- Step 4: GET status (wait 2s) ---"
Start-Sleep -Seconds 2
try {
    $statusResp = Invoke-RestMethod -Uri "http://localhost:8080/api/projects/$projectId/ai-plans/$planId/status" -Method Get -WebSession $s
    $results += "Response: status=$($statusResp.status) last_error=$($statusResp.last_error)"
    $results += "Result: PASS (endpoint reachable)"
} catch {
    $results += "Result: FAIL - Exception: $_"
}
$results += ""

# Step 5: Cache-Control header
$results += "--- Step 5: Verify Cache-Control header ---"
try {
    $headers = (Invoke-WebRequest -Uri "http://localhost:8080/api/projects/$projectId/ai-plans/$planId/status" -Method Get -WebSession $s -UseBasicParsing).Headers
    $cc = $headers['Cache-Control']
    $results += "Cache-Control: $cc"
    if ($cc -match 'no-store|no-cache|must-revalidate') { $results += "Result: PASS" } else { $results += "Result: FAIL" }
} catch {
    $results += "Result: FAIL - Exception: $_"
}
$results += ""

# Step 6: cleanup-ai-plans (first call)
$results += "--- Step 6: POST /api/storage/cleanup-ai-plans (1st) ---"
try {
    $cleanupResp = Invoke-RestMethod -Uri "http://localhost:8080/api/storage/cleanup-ai-plans" -Method Post -WebSession $s
    $results += "Response: deleted=$($cleanupResp.deleted)"
    $results += "Result: PASS"
} catch {
    $results += "Result: FAIL - Exception: $_"
}
$results += ""

# Step 7: cleanup-ai-plans (second call)
$results += "--- Step 7: POST /api/storage/cleanup-ai-plans (2nd, expect deleted=0) ---"
try {
    $cleanupResp2 = Invoke-RestMethod -Uri "http://localhost:8080/api/storage/cleanup-ai-plans" -Method Post -WebSession $s
    $results += "Response: deleted=$($cleanupResp2.deleted)"
    if ($cleanupResp2.deleted -eq 0) { $results += "Result: PASS (deleted=0)" } else { $results += "Result: FAIL (deleted != 0)" }
} catch {
    $results += "Result: FAIL - Exception: $_"
}
$results += ""

# Step 8: Cancel nonexistent export (expect 404)
$results += "--- Step 8: POST /api/exports/999999/cancel (expect 404) ---"
try {
    Invoke-RestMethod -Uri "http://localhost:8080/api/exports/999999/cancel" -Method Post -WebSession $s
    $results += "Result: FAIL - expected 404 but request succeeded"
} catch {
    $statusCode = $_.Exception.Response.StatusCode.value__
    $results += "StatusCode: $statusCode Expected: 404"
    if ($statusCode -eq 404) { $results += "Result: PASS" } else { $results += "Result: FAIL" }
}
$results += ""

# Step 9: verify_no_test_helpers_in_prod.sh
$results += "--- Step 9: scripts/verify_no_test_helpers_in_prod.sh ---"
try {
    $shOutput = & bash scripts/verify_no_test_helpers_in_prod.sh 2>&1
    $shExit = $LASTEXITCODE
    $results += "ExitCode: $shExit Expected: 0"
    $results += "Output: $($shOutput -join ' | ')"
    if ($shExit -eq 0) { $results += "Result: PASS" } else { $results += "Result: FAIL" }
} catch {
    $results += "Result: FAIL - Exception: $_"
}
$results += ""

# Summary
$results += "==== Smoke Test Summary ===="
$passCount = ($results | Where-Object { $_ -match '^Result: PASS' }).Count
$failCount = ($results | Where-Object { $_ -match '^Result: FAIL' }).Count
$results += "PASS: $passCount / FAIL: $failCount"

# Write to file
$reportPath = "docs\test-results-docker-smoke-v525.txt"
$results -join "`r`n" | Out-File -FilePath $reportPath -Encoding utf8
Write-Host "Written to $reportPath"
Write-Host ""
Write-Host "==== Smoke Test Summary ===="
$results | ForEach-Object { Write-Host $_ }
