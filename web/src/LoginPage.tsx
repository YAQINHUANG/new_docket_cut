import { useState } from "react";
import { login } from "./api";
import { SettingsPanel } from "./SettingsPanel";

export function LoginPage({ onLoggedIn }: { onLoggedIn: () => void }) {
  const [u, setU] = useState("");
  const [p, setP] = useState("");
  const [err, setErr] = useState("");
  const [loading, setLoading] = useState(false);
  // 首次启动且未配置 apiBase 时自动展开 SettingsPanel 引导配置（切片51）
  const [showSettings, setShowSettings] = useState(() => {
    try { return !localStorage.getItem("apiBase"); } catch { return false; }
  });
  async function submit() {
    if (loading) return;
    setLoading(true);
    try { await login(u, p); onLoggedIn(); }
    catch { setErr("登录失败"); }
    finally { setLoading(false); }
  }
  return (
    <div className="phone">
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
        <h2>登录</h2>
        {/* 设置按钮：展开/收起后端地址配置面板 */}
        <button
          onClick={() => setShowSettings((s) => !s)}
          aria-label="设置"
          style={{ minHeight: 44, minWidth: 44, background: "transparent", border: "1px solid #333", borderRadius: 8, color: "#eee", fontSize: 18, cursor: "pointer" }}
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
      {err && <p style={{ color: "salmon" }}>{err}</p>}
    </div>
  );
}
