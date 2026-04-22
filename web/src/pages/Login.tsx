import { type FormEvent, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { apiPost } from "../api";

type Props = { onLoggedIn: () => void };

export function Login({ onLoggedIn }: Props) {
  const nav = useNavigate();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [err, setErr] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setErr(null);
    setPending(true);
    try {
      await apiPost("/api/auth/login", { username, password });
      onLoggedIn();
      nav("/");
    } catch (e) {
      setErr(e instanceof Error ? e.message : "登录失败");
    } finally {
      setPending(false);
    }
  }

  return (
    <div className="auth-card">
      <h1>登录</h1>
      <p className="muted">使用已注册账号访问你的音乐库</p>
      <form onSubmit={onSubmit} className="form">
        <label>
          用户名
          <input
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            autoComplete="username"
            required
            minLength={3}
          />
        </label>
        <label>
          密码
          <input
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            autoComplete="current-password"
            required
            minLength={8}
          />
        </label>
        {err ? <p className="error">{err}</p> : null}
        <button type="submit" className="btn primary wide" disabled={pending}>
          {pending ? "请稍候…" : "登录"}
        </button>
      </form>
      <p className="muted small">
        没有账号？<Link to="/register">注册</Link>
      </p>
    </div>
  );
}
