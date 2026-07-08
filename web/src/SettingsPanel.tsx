import { useState, memo } from "react";
import { setApiBase } from "./api";
import { setNativePref, removeNativePref } from "./native";

// 后端地址设置面板（v1.5 切片51）
// 用于 L-11 原生壳跨域场景：用户配置后端 base URL 后，所有 fetch/WS/媒体 URL 拼接该地址
// 默认空字符串保持 PWA 同源行为，无需配置
function SettingsPanelBase() {
  const [value, setValue] = useState("");
  const [error, setError] = useState("");
  // 是否已配置：从 localStorage 读取初始值（启动时 initApiBaseFromStorage 已同步到 apiBase）
  const [configured, setConfigured] = useState(() => {
    try { return !!localStorage.getItem("apiBase"); } catch { return false; }
  });

  // 校验 URL：仅允许 http/https，禁止 query/fragment
  const validate = (url: string): string => {
    if (!url) return "请输入后端地址";
    try {
      const parsed = new URL(url);
      if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return "仅支持 http/https 协议";
      if (parsed.search || parsed.hash) return "地址不能包含查询参数或锚点";
      return "";
    } catch {
      return "地址格式不合法";
    }
  };

  const save = () => {
    const err = validate(value);
    if (err) { setError(err); return; }
    setApiBase(value); // 同步生效（api.ts 模块变量）
    try { localStorage.setItem("apiBase", value); } catch { /* localStorage 被禁用时静默降级 */ }
    setConfigured(true);
    setError("");
    // v1.6 双写：原生壳异步持久化到 Preferences（浏览器环境内部降级到 localStorage.setItem，幂等）
    setNativePref("apiBase", value).catch((e) => console.warn("setNativePref failed:", e));
  };

  const clear = () => {
    setApiBase("");
    try { localStorage.removeItem("apiBase"); } catch { /* localStorage 被禁用时静默降级 */ }
    setConfigured(false);
    setValue("");
    setError("");
    // v1.6 双写：原生壳异步清除 Preferences
    removeNativePref("apiBase").catch((e) => console.warn("removeNativePref failed:", e));
  };

  // 触摸命中区 ≥44pt
  const touchStyle: React.CSSProperties = { minHeight: 44, padding: "8px 16px" };

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: 8, padding: 12, border: "1px solid #333", borderRadius: 8, background: "#1a1a1a", color: "#eee" }}>
      <h3 style={{ margin: 0, fontSize: 14 }}>后端地址设置</h3>
      {configured && <p style={{ margin: 0, color: "#4ade80", fontSize: 12 }}>后端地址已配置</p>}
      <input
        type="text"
        maxLength={2000}
        value={value}
        onChange={(e) => setValue(e.target.value)}
        placeholder="https://nas.tail-xxxx.ts.net:8080"
        style={{ ...touchStyle, background: "#000", color: "#eee", border: "1px solid #444", borderRadius: 6, fontSize: 14 }}
      />
      {error && <p style={{ margin: 0, color: "salmon", fontSize: 12 }}>{error}</p>}
      <div style={{ display: "flex", gap: 8 }}>
        <button onClick={save} style={{ ...touchStyle, flex: 1, background: "#2563eb", color: "#fff", border: "none", borderRadius: 6, fontSize: 14 }}>保存</button>
        <button onClick={clear} style={{ ...touchStyle, flex: 1, background: "#374151", color: "#eee", border: "none", borderRadius: 6, fontSize: 14 }}>清除</button>
      </div>
    </div>
  );
}

export const SettingsPanel = memo(SettingsPanelBase);
