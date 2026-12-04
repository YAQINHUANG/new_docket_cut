import { useEffect, useState, memo } from "react";
import { health, setApiBase, type HealthStatus } from "./api";
import { isNativePlatform, setNativePref, removeNativePref } from "./native";
import { useTheme, type ThemePref } from "./theme";
import { PreviewQualitySetting } from "./PreviewQualitySetting";

// 后端地址设置面板（v1.5 切片51）
// 用于 L-11 原生壳跨域场景：用户配置后端 base URL 后，所有 fetch/WS/媒体 URL 拼接该地址
// 默认空字符串保持 PWA 同源行为，无需配置
// v1.7 切片56 修复：P1-SEC-2 原生壳强制 https / P2-SEC-1 日志脱敏 / P2-PERF-6 validate 外提
// v5.33：新增主题切换三态（深色/浅色/跟随系统）+ 内联配色变量化

// P2-PERF-6: validate 外提到组件外，避免每次 re-render 重建函数
// P1-SEC-2: 原生壳强制 https（http 明文在原生 WebView 中易被中间人攻击）
function validateApiBase(url: string): string {
  if (!url) return "请输入后端地址";
  try {
    const parsed = new URL(url);
    if (isNativePlatform() && parsed.protocol !== "https:") return "原生 App 仅支持 https 协议";
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return "仅支持 http/https 协议";
    if (parsed.search || parsed.hash) return "地址不能包含查询参数或锚点";
    return "";
  } catch {
    return "地址格式不合法";
  }
}

// P2-SEC-1: 日志脱敏，仅记录错误类型避免泄露 apiBase 值
function sanitizeError(e: unknown): string {
  return e instanceof Error ? e.name : typeof e;
}

const encoderFields = [
  ["encoder", "普通导出"],
  ["encoder_4k", "4K 导出"],
  ["proxy_encoder", "预览代理"],
] as const;

function encoderLabel(encoder?: string) {
  if (!encoder) return "暂无法读取";
  if (encoder === "libx264" || encoder === "libx265") return `软件编码（${encoder}）`;
  if (/_(qsv|nvenc|vaapi|amf|videotoolbox)$/.test(encoder)) return `硬件编码（${encoder}）`;
  return encoder;
}

function publicationLabel(status: NonNullable<HealthStatus["data_directory"]>) {
  if (status.publication) return "可用";
  if (status.upload_publication === false && status.export_publication) return "上传素材不可用，请核对数据目录";
  if (status.export_publication === false && status.upload_publication) return "保存成片不可用，请核对数据目录";
  return "不可用，请核对数据目录";
}

export function EncoderStatus() {
  const [status, setStatus] = useState<HealthStatus>();
  useEffect(() => {
    const controller = new AbortController();
    void health(controller.signal, true).then((data) => {
      if (!controller.signal.aborted) setStatus(data);
    });
    return () => controller.abort();
  }, []);

  return (
    <div>
      <h3 style={{ margin: "8px 0 4px", fontSize: 14 }}>当前编码方式</h3>
      <dl style={{ display: "grid", gridTemplateColumns: "auto 1fr", gap: "4px 12px", margin: 0, fontSize: 13 }}>
        {encoderFields.map(([field, label]) => (
          <div key={field} style={{ display: "contents" }}>
            <dt>{label}</dt>
            <dd style={{ margin: 0, overflowWrap: "anywhere" }}>{status ? encoderLabel(status[field]) : "正在读取…"}</dd>
          </div>
        ))}
      </dl>
      <h3 style={{ margin: "8px 0 4px", fontSize: 14 }}>数据目录自检</h3>
      {status?.data_directory ? (
        <dl style={{ display: "grid", gridTemplateColumns: "auto 1fr", gap: "4px 12px", margin: 0, fontSize: 13 }}>
          <dt>数据目录顶层写入</dt><dd style={{ margin: 0 }}>{status.data_directory.writable ? "可写" : "不可写"}</dd>
          {status.data_directory.publication !== undefined && <>
            <dt>保存成片和素材</dt><dd style={{ margin: 0 }}>{publicationLabel(status.data_directory)}</dd>
          </>}
          {!status.data_directory.writable && status.data_directory.export_publication && <>
            <dt>保存成片</dt><dd style={{ margin: 0 }}>{status.data_directory.keyframe_export
              ? "普通成片和带关键帧的成片均可保存" : "普通成片可保存"}</dd>
          </>}
          {status.data_directory.export_publication && status.data_directory.keyframe_export === false && <>
            <dt>带关键帧的成片</dt><dd style={{ margin: 0 }}>暂不可用，请核对数据目录</dd>
          </>}
          <dt>文件标记（扩展属性）</dt><dd style={{ margin: 0 }}>{status.data_directory.xattrs ? "支持" : "不支持"}</dd>
        </dl>
      ) : <p>{status ? "暂无法读取" : "正在读取…"}</p>}
    </div>
  );
}

// v5.33 主题切换三态按钮组
function ThemeToggle() {
  const { pref, setPref } = useTheme();
  // 触摸命中区 ≥44pt
  const touchStyle: React.CSSProperties = { minHeight: 44, minWidth: 44, padding: "8px 12px", flex: 1, borderRadius: 6, fontSize: 14, border: "none" };
  const options: { value: ThemePref; label: string }[] = [
    { value: "dark", label: "深色" },
    { value: "light", label: "浅色" },
    { value: "system", label: "跟随系统" },
  ];
  return (
    <div style={{ display: "flex", gap: 8 }}>
      {options.map((opt) => (
        <button
          key={opt.value}
          type="button"
          onClick={() => setPref(opt.value)}
          aria-label={opt.label}
          aria-pressed={pref === opt.value}
          style={{
            ...touchStyle,
            background: pref === opt.value ? "var(--color-accent)" : "var(--color-muted)",
            color: pref === opt.value ? "var(--color-accent-text)" : "var(--color-muted-text)",
          }}
        >
          {opt.label}
        </button>
      ))}
    </div>
  );
}

function SettingsPanelBase() {
  const [value, setValue] = useState("");
  const [error, setError] = useState("");
  // 是否已配置：从 localStorage 读取初始值（启动时 initApiBaseFromStorage 已同步到 apiBase）
  const [serverAddress, setServerAddress] = useState(() => {
    try { return localStorage.getItem("apiBase") ?? ""; } catch { return ""; }
  });

  const save = () => {
    const err = validateApiBase(value);
    if (err) { setError(err); return; }
    setApiBase(value); // 同步生效（api.ts 模块变量）
    try { localStorage.setItem("apiBase", value); } catch { /* localStorage 被禁用时静默降级 */ }
    setServerAddress(value);
    setError("");
    // v1.6 双写：原生壳异步持久化到 Preferences（P1-PERF-5: 浏览器环境 no-op，已由上方 localStorage.setItem 处理）
    setNativePref("apiBase", value).catch((e) => console.warn("setNativePref failed:", sanitizeError(e)));
  };

  const clear = () => {
    setApiBase("");
    try { localStorage.removeItem("apiBase"); } catch { /* localStorage 被禁用时静默降级 */ }
    setServerAddress("");
    setValue("");
    setError("");
    // v1.6 双写：原生壳异步清除 Preferences（P1-PERF-5: 浏览器环境 no-op）
    removeNativePref("apiBase").catch((e) => console.warn("removeNativePref failed:", sanitizeError(e)));
  };

  // 触摸命中区 ≥44pt
  const touchStyle: React.CSSProperties = { minHeight: 44, padding: "8px 16px" };

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: 8, padding: 12, border: "1px solid var(--color-border)", borderRadius: 8, background: "var(--color-surface-2)", color: "var(--color-text)" }}>
      <h3 style={{ margin: 0, fontSize: 14 }}>后端地址设置</h3>
      {serverAddress && <p style={{ margin: 0, color: "var(--color-success)", fontSize: 12 }}>后端地址已配置</p>}
      <input
        type="text"
        maxLength={2000}
        value={value}
        onChange={(e) => setValue(e.target.value)}
        placeholder="https://nas.tail-xxxx.ts.net:8080"
        style={{ ...touchStyle, background: "var(--color-bg)", color: "var(--color-text)", border: "1px solid var(--color-border-2)", borderRadius: 6, fontSize: 14 }}
      />
      {error && <p style={{ margin: 0, color: "var(--color-error)", fontSize: 12 }}>{error}</p>}
      <div style={{ display: "flex", gap: 8 }}>
        <button onClick={save} style={{ ...touchStyle, flex: 1, background: "var(--color-accent)", color: "var(--color-accent-text)", border: "none", borderRadius: 6, fontSize: 14 }}>保存</button>
        <button onClick={clear} style={{ ...touchStyle, flex: 1, background: "var(--color-muted)", color: "var(--color-muted-text)", border: "none", borderRadius: 6, fontSize: 14 }}>清除</button>
      </div>
      {/* v5.33 主题切换 */}
      <h3 style={{ margin: "8px 0 0", fontSize: 14 }}>主题</h3>
      <ThemeToggle />
      <PreviewQualitySetting />
      <EncoderStatus key={serverAddress} />
    </div>
  );
}

export const SettingsPanel = memo(SettingsPanelBase);
