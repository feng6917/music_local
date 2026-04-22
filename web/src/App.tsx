import { useCallback, useEffect, useState } from "react";
import { Navigate, Route, Routes, useNavigate } from "react-router-dom";
import type { Me } from "./api";
import { apiGet } from "./api";
import { Home } from "./pages/Home";
import { Login } from "./pages/Login";
import { Register } from "./pages/Register";

export default function App() {
  const [me, setMe] = useState<Me | null | undefined>(undefined);
  const nav = useNavigate();

  const refreshMe = useCallback(() => {
    apiGet<Me>("/api/me")
      .then(setMe)
      .catch(() => setMe(null));
  }, []);

  useEffect(() => {
    refreshMe();
  }, [refreshMe]);

  if (me === undefined) {
    return (
      <div className="shell phone-shell loading-screen">
        <div className="loading-dot" />
        <p>加载中…</p>
      </div>
    );
  }

  return (
    <div className="shell phone-shell">
      <header className="top">
        <button type="button" className="brand" onClick={() => nav("/")}>
          Music Local
        </button>
        <nav className="nav-actions">
          {me ? (
            <>
              <span className="user-pill">{me.username}</span>
              <button
                type="button"
                className="btn ghost"
                onClick={async () => {
                  await fetch("/api/auth/logout", {
                    method: "POST",
                    credentials: "include",
                  });
                  setMe(null);
                  nav("/login");
                }}
              >
                退出
              </button>
            </>
          ) : (
            <>
              <button type="button" className="btn ghost" onClick={() => nav("/login")}>
                登录
              </button>
              <button type="button" className="btn primary" onClick={() => nav("/register")}>
                注册
              </button>
            </>
          )}
        </nav>
      </header>
      <main className="main">
        <Routes>
          <Route
            path="/login"
            element={me ? <Navigate to="/" replace /> : <Login onLoggedIn={refreshMe} />}
          />
          <Route
            path="/register"
            element={me ? <Navigate to="/" replace /> : <Register onRegistered={refreshMe} />}
          />
          <Route path="/" element={me ? <Home /> : <Navigate to="/login" replace />} />
          {/* 防止误导航到与歌单 scope 同名的路径时出现无匹配路由白屏 */}
          <Route path="/liked" element={<Navigate to="/" replace />} />
          <Route path="/all" element={<Navigate to="/" replace />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </main>
    </div>
  );
}
