import { useState, useRef, useEffect } from "react";
import { isApiBaseConfigured, login } from "./api";
import { SettingsPanel } from "./SettingsPanel";
import { formatError } from "./utils/formatError";
import { isNativePlatform } from "./native";

export function LoginPage({ onLoggedIn }: { onLoggedIn: () => void }) {
  const [u, setU] = useState("");
  const [p, setP] = useState("");
  const [err, setErr] = useState("");
  const [loading, setLoading] = useState(false);
  const mountedRef = useRef(true);
  // 首次启动且未配置 apiBase 时自动展开 SettingsPanel 引导配置（切片51）
  const [showSettings, setShowSettings] = useState(() => {
    try { return !localStorage.getItem("apiBase"); } catch { return false; }
  });
  useEffect(() => {
    mountedRef.current = true;
    return () => { mountedRef.current = false; };
  }, []);
  async function submit() {
    if (loading) return;
    if (isNativePlatform() && !isApiBaseConfigured()) {
      setErr("请先配置 HTTPS 后端地址。");
      return;
    }
    setLoading(true);
    try {
      await login(u, p);
      if (!mountedRef.current) return;
      onLoggedIn();
    } catch (e) {
      if (!mountedRef.current) return;
      setErr(formatError("登录失败", "账号或密码错误，或服务暂时不可用。建议：检查凭据后重试，或联系管理员。", e));
    } finally {
      if (mountedRef.current) setLoading(false);
    }
  }
  return (
    <div className="phone">
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
        <h2>登录</h2>
        {/* 设置按钮：展开/收起后端地址配置面板 */}
        <button
          onClick={() => setShowSettings((s) => !s)}
          aria-label="设置"
          style={{ minHeight: 44, minWidth: 44, background: "transparent", border: "1px solid var(--color-border)", borderRadius: 8, color: "var(--color-text)", fontSize: 18, cursor: "pointer" }}
        >
          ⚙
        </button>
      </div>
      {showSettings && (
        <div style={{ marginBottom: 12 }}>
          <SettingsPanel />
        </div>
      )}
      <input placeholder="用户名" value={u} onChange={(e) => setU(e.target.value)}
        onKeyDown={(e) => e.key === "Enter" && submit()} />
      <div style={{ height: 8 }} />
      <input placeholder="密码" type="password" value={p} onChange={(e) => setP(e.target.value)}
        onKeyDown={(e) => e.key === "Enter" && submit()} />
      <div style={{ height: 12 }} />
      <button onClick={submit} disabled={loading}>{loading ? "登录中..." : "登录"}</button>
      {err && <p style={{ color: "var(--color-error)" }}>{err}</p>}
    </div>
  );
}
