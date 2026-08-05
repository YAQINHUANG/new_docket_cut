import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const scriptPath = join(dirname(fileURLToPath(import.meta.url)), "browser-smoke-v539.mjs");
const source = readFileSync(scriptPath, "utf8");
const redroidScriptPath = join(dirname(fileURLToPath(import.meta.url)), "..", "..", "scripts", "redroid-smoke-v539.ps1");
const redroidSource = readFileSync(redroidScriptPath, "utf8");

describe("v5.39 浏览器验收脚本契约", () => {
  it("必须自主管理服务并验证当前构建资产", () => {
    expect(source).toContain("startManagedServer");
    expect(source).toContain("stopManagedServer");
    expect(source).toContain("verifyCurrentAssets");
  });

  it("必须直接启动受控服务二进制，避免 go run 子进程遗留阻塞清理", () => {
    expect(source).toContain('["build", "-o", serverExecutable, "./cmd/server"]');
    expect(source).toContain("spawn(serverExecutable");
    expect(source).not.toContain('spawn(goCommand, ["run", "./cmd/server"]');
  });

    it("必须在受控服务释放文件句柄后重试临时目录清理", () => {
      expect(source).toContain("removeManagedTempRoot");
      expect(source).toContain("while (Date.now() < cleanupDeadline)");
      expect(source).toContain("waitForManagedProcessExit");
      expect(source).toContain("tasklist");
    });

    it("Windows 受控服务必须保持可等待的子进程并关闭继承流", () => {
      expect(source).not.toContain("detached: true");
      expect(source).toContain("windowsHide: true");
      expect(source).not.toContain("serverProcess.unref()");
      expect(source).toContain('stdio: "ignore"');
    });

    it("Windows 临时目录清理必须用独立参数调用系统级兜底", () => {
      expect(source).toContain('rmdir /s /q "%V539_CLEANUP_TARGET%"');
      expect(source).toContain("V539_CLEANUP_TARGET: target");
      expect(source).toContain("existsSync(target)");
      expect(source).not.toContain('rmdir /s /q "${target}"');
      expect(source).not.toContain("$args[0]");
    });

    it("受控服务构建必须使用本轮隔离的 Go 临时目录", () => {
      expect(source).toContain("buildEnv");
      expect(source).toContain("GOCACHE");
      expect(source).toContain("GOTMPDIR");
      expect(source).toContain("serverTempRoot");
    });

    it("最终报告必须在浏览器和受控服务清理后写入，并传播清理失败", () => {
      const reportWrite = source.indexOf("writeFileSync(reportPath");
      const browserClose = source.indexOf("await browser.close()");
      const serverStop = source.indexOf("await stopManagedServer()");
      expect(browserClose).toBeGreaterThan(-1);
      expect(serverStop).toBeGreaterThan(-1);
      expect(browserClose).toBeLessThan(reportWrite);
      expect(serverStop).toBeLessThan(reportWrite);
      expect(source).toContain("report.browserCleanup");
      expect(source).toContain("report.serverCleanup");
    });

  it("必须监听请求和 WebSocket，并使用条件等待", () => {
    expect(source).toContain('page.on("request"');
    expect(source).toContain('page.on("websocket"');
    expect(source).toContain("waitForTabReady");
    expect(source).not.toContain("page.waitForTimeout(200)");
  });

  it("素材页必须等待素材列表数据就绪后再测量控件", () => {
    expect(source).toContain("selectAllVideos");
    expect(source).toContain('page.getByRole("button", { name: UI.selectAllVideos, exact: true }).waitFor');
    expect(source).not.toContain("(loadingText) => !document.body.innerText.includes(loadingText)");
  });
});

describe("v5.39 redroid 替代验收脚本契约", () => {
  it("必须重建当前 web dist 并拒绝复用已占用的服务端口", () => {
    expect(redroidSource).toContain("npm.cmd");
    expect(redroidSource).toContain("run build");
    expect(redroidSource).toContain("Get-NetTCPConnection");
  });

  it("必须从当前 dist 同步并重建 APK 后再安装，不能复用旧工件", () => {
    expect(redroidSource).toContain("cap.cmd");
    expect(redroidSource).toContain("copy android");
    expect(redroidSource).toContain("assembleDebug");
    expect(redroidSource).toContain("--rerun-tasks");
    expect(redroidSource).toContain("apkBuildStart");
  });

  it("必须把服务、APK、WebView 和浏览器失败传播为非零退出码", () => {
    expect(redroidSource).toContain("if (-not $healthReady)");
    expect(redroidSource).toContain("$install.ExitCode -ne 0");
    expect(redroidSource).toContain("$appUi.Ready");
    expect(redroidSource).toContain("$topActivityLine");
    expect(redroidSource).toContain("if ($null -ne $topActivityLine)");
    expect(redroidSource).toContain("$failures.Count");
  });

  it("topActivity 查询失败必须进入统一失败聚合", () => {
    expect(redroidSource).toContain("$top.ExitCode -ne 0");
    expect(redroidSource).toContain("$null -eq $topActivityLine");
    expect(redroidSource).toContain("topActivity query failed");
  });

  it("必须主动连接并确认 redroid ADB 状态，不能依赖历史会话", () => {
    expect(redroidSource).toContain('Invoke-ExternalWithTimeout -FilePath "adb.exe" -Arguments @("connect", $Serial)');
    expect(redroidSource).toContain('Invoke-Adb @("get-state")');
    expect(redroidSource).toContain("adb_state_ready");
  });

  it("网络错误页不得被计为 PWA 页面成功", () => {
    expect(redroidSource).toContain('$networkError = $page.Xml -match "网络错误"');
    expect(redroidSource).toContain("$page.Ready -and -not $networkError");
    expect(redroidSource).toContain("检测到网络错误页面");
  });

  it("必须显式区分本机健康地址与 redroid 可达 BaseUrl", () => {
    expect(redroidSource).toContain('[string]$HealthUrl = "http://127.0.0.1:8080"');
    expect(redroidSource).toContain("$healthBaseUri = [Uri]::new($HealthUrl)");
    expect(redroidSource).toContain('$healthUri = [Uri]::new($healthBaseUri, "/health")');
    expect(redroidSource).toContain('$health = Invoke-WebRequest -Uri $healthUri');
    expect(redroidSource).toContain('"redroid_health_url=$HealthUrl"');
    expect(redroidSource).not.toContain('Invoke-WebRequest -Uri ("http://127.0.0.1:{0}/health" -f $baseUri.Port)');
  });

  it("服务端口必须由同一个 ServicePort 参数注入配置、校验和监听检查", () => {
    expect(redroidSource).toContain('[int]$ServicePort = 8080');
    expect(redroidSource).toContain('addr: ":$ServicePort"');
    expect(redroidSource).toContain('New-IsolatedServerConfig -SourceConfig (Join-Path $repo "config.yaml") -ServicePort $ServicePort');
    expect(redroidSource).toContain('$baseUri.Port -ne $ServicePort');
    expect(redroidSource).toContain('$healthBaseUri.Port -ne $ServicePort');
    expect(redroidSource).toContain('Get-NetTCPConnection -LocalPort $ServicePort');
  });

  it("登录 UI 节点匹配必须允许 class、text 和 bounds 属性任意顺序", () => {
    expect(redroidSource).toContain('<node(?=[^>]*class="android\\.widget\\.EditText")');
    expect(redroidSource).toContain('<node(?=[^>]*text="登录")');
    expect(redroidSource).toContain('(?=[^>]*class="android\\.widget\\.Button")');
    expect(redroidSource).toContain('bounds="\\[(\\d+),(\\d+)\\]\\[(\\d+),(\\d+)\\]"');
    expect(redroidSource).not.toContain('class="android.widget.EditText"[^>]*bounds=');
    expect(redroidSource).not.toContain('text="登录"[^>]*class="android.widget.Button"[^>]*bounds=');
  });

  it("必须固定 5554 替代端口并拒绝 URL 凭据/查询参数", () => {
    expect(redroidSource).toContain("$Serial -notmatch");
    expect(redroidSource).toContain("-ne 5554");
    expect(redroidSource).toContain("$baseUri.UserInfo");
    expect(redroidSource).toContain("$baseUri.Query");
    expect(redroidSource).toContain("$baseUri.Fragment");
    expect(redroidSource).toContain('$baseUri.Scheme -ne "http"');
    expect(redroidSource).toContain('$healthBaseUri.Scheme -ne "http"');
  });

  it("受控服务必须使用临时隔离 CONFIG、DataDir 和 media_roots", () => {
    expect(redroidSource).toContain("New-IsolatedServerConfig");
    expect(redroidSource).toContain("-Environment @{ CONFIG = $smokeEnvironment.ConfigPath }");
    expect(redroidSource).toContain("redroid_config_isolated=True");
    expect(redroidSource).toContain("smokeEnvironment.ConfigPath");
    expect(redroidSource).not.toMatch(/}\s+-ArgumentList\s+\$repo\s*$/m);
  });

  it("ADB 调用必须有显式超时并传播超时失败", () => {
    expect(redroidSource).toContain("Invoke-ExternalWithTimeout");
    expect(redroidSource).toContain("TimeoutSec");
    expect(redroidSource).toContain("$result.TimedOut");
    expect(redroidSource).toContain("adb command timed out");
  });

  it("受控服务必须直接启动并树状终止，不能留下 Start-Job/go run", () => {
    expect(redroidSource).toContain("Start-Process");
    expect(redroidSource).toContain("Kill($true)");
    expect(redroidSource).toContain("$serverProcess");
    expect(redroidSource).not.toContain("Start-Job");
    expect(redroidSource).not.toContain("Stop-Job");
  });

  it("运行时密码不得作为 adb input text 命令参数", () => {
    expect(redroidSource).toContain("StandardInput");
    expect(redroidSource).toContain("passwordFile");
    expect(redroidSource).toContain('input text "$(cat');
    expect(redroidSource).not.toContain('(\"shell\", \"input\", \"text\", $Password)');
  });

  it("密码输入必须在设备侧脚本中执行，避免 Windows adb 参数转义丢失", () => {
    expect(redroidSource).toContain("New-DevicePasswordInputScript");
    expect(redroidSource).toContain("$passwordInputScript");
    expect(redroidSource).toContain('Invoke-Adb @(\"shell\", \"sh\", $passwordInputScript, $passwordFile)');
    expect(redroidSource).toContain('input text \"$(cat \"$1\" | sed');
    expect(redroidSource).not.toContain("$passwordCommand =");
    expect(redroidSource).not.toContain('"-c", $passwordCommand');
  });

  it("首次启动提示必须按 UI bounds 逐个关闭，不能依赖固定坐标", () => {
    expect(redroidSource).toContain("function Dismiss-UiPrompt");
    expect(redroidSource).toContain("Get-BoundsCenter $promptMatch");
    expect(redroidSource).toContain("Dismiss-UiPrompt");
    expect(redroidSource).not.toContain('"360", "1058"');
  });

  it("登录输入框清空必须使用组合键，避免残留用户名导致假失败", () => {
    expect(redroidSource).toContain('"input", "keycombination", "113", "29"');
    expect(redroidSource).not.toContain('"input", "keyevent", "113"');
  });

  it("首次引导地址栏不可见但页面导航成功时不得误报浏览器失败", () => {
    expect(redroidSource).toContain("if (-not $browser.AddressReady -and -not $browser.PageReady)");
  });

  it("密码文件写入失败时也必须保留路径并进入 finally 清理", () => {
    const passwordPathAssignment = redroidSource.indexOf('$passwordFile = "/data/local/tmp/new-docket-cut-redroid-password-');
    const passwordWrite = redroidSource.indexOf("New-DevicePasswordFile -Password $Password -PasswordFile $passwordFile");
    const passwordCleanup = redroidSource.indexOf("Remove-DevicePasswordFile -PasswordFile $passwordFile");
    expect(passwordPathAssignment).toBeGreaterThan(-1);
    expect(passwordWrite).toBeGreaterThan(passwordPathAssignment);
    expect(passwordCleanup).toBeGreaterThan(passwordWrite);
    expect(redroidSource).toContain("finally");
  });

  it("密码临时文件删除后必须复核设备端路径不存在", () => {
    expect(redroidSource).toContain("function Assert-DevicePathAbsent");
    expect(redroidSource).toContain('Invoke-Adb @("shell", "test", "!", "-e", $RemotePath)');
    expect(redroidSource).toContain("Assert-DevicePathAbsent -RemotePath $PasswordFile");
    expect(redroidSource).toContain("Remove-DevicePasswordFile -PasswordFile $passwordInputScript");
    expect(redroidSource).toContain("Remove-DevicePasswordFile -PasswordFile $passwordFile");
  });

  it("清理失败不得覆盖主体 redroid 失败退出码", () => {
    expect(redroidSource).toContain("$script:requestedExitCode = 1");
    expect(redroidSource).toContain("$script:requestedExitCode = 5");
    expect(redroidSource).toContain("$script:requestedExitCode = 0");
    expect(redroidSource).toContain("if ($script:requestedExitCode -eq 0) { exit 6 }");
  });

  it("外部命令超时后必须等待已启动的输出任务收尾", () => {
    expect(redroidSource).toContain("$stdoutTask.IsCompleted");
    expect(redroidSource).toContain("$stderrTask.IsCompleted");
  });

  it("临时目录清理失败必须进入失败证据，不能静默吞掉", () => {
    expect(redroidSource).toContain("redroid_cleanup_ok=");
    expect(redroidSource).toContain("Remove-Item -LiteralPath $smokeEnvironment.Root -Recurse -Force -ErrorAction Stop");
    expect(redroidSource).not.toContain("Remove-Item -LiteralPath $smokeEnvironment.Root -Recurse -Force -ErrorAction SilentlyContinue");
  });

  it("网络生命周期断言不得用固定 sleep 替代条件等待", () => {
    expect(source).toContain("waitForLoadState");
    expect(source).not.toContain("await sleep(300)");
    expect(source).not.toContain("await sleep(750)");
  });
});
