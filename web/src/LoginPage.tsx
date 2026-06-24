import { useState } from "react";
import { login } from "./api";

export function LoginPage({ onLoggedIn }: { onLoggedIn: () => void }) {
  const [u, setU] = useState("");
  const [p, setP] = useState("");
  const [err, setErr] = useState("");
  const [loading, setLoading] = useState(false);
  async function submit() {
    if (loading) return;
    setLoading(true);
    try { await login(u, p); onLoggedIn(); }
    catch { setErr("登录失败"); }
    finally { setLoading(false); }
  }
  return (
    <div className="phone">
      <h2>登录</h2>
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
