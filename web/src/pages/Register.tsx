import { type FormEvent, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { apiPost } from "../api";

type Props = { onRegistered: () => void };

export function Register({ onRegistered }: Props) {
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
      await apiPost("/api/auth/register", { username, password });
      onRegistered();
      nav("/");
    } catch (e) {
      setErr(e instanceof Error ? e.message : "注册失败");
    } finally {
      setPending(false);
    }
  }

  return (
    <div className="auth-card">
      <h1>注册</h1>
      <p className="muted">用户名 3–32 字符，密码至少 8 位</p>
      <form onSubmit={onSubmit} className="form">
        <label>
          用户名
          <input
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            autoComplete="username"
            required
            minLength={3}
            maxLength={32}
          />
        </label>
        <label>
          密码
          <input
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            autoComplete="new-password"
            required
            minLength={8}
          />
        </label>
        {err ? <p className="error">{err}</p> : null}
        <button type="submit" className="btn primary wide" disabled={pending}>
          {pending ? "请稍候…" : "创建账号"}
        </button>
      </form>
      <p className="muted small">
        已有账号？<Link to="/login">登录</Link>
      </p>
    </div>
  );
}
