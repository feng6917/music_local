package api

import (
	"context"
	"net/http"
	"strings"

	"zhst_self/music_local/internal/auth"
)

type ctxKey int

const keyUser ctxKey = 1

type UserCtx struct {
	ID       int64
	Username string
}

func UserFromCtx(ctx context.Context) (UserCtx, bool) {
	u, ok := ctx.Value(keyUser).(UserCtx)
	return u, ok
}

func (s *Server) withAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := readToken(r)
		if tok == "" {
			Err(w, http.StatusUnauthorized, "未登录")
			return
		}
		claims, err := auth.Parse(tok, s.cfg.JWTSecret)
		if err != nil {
			Err(w, http.StatusUnauthorized, "登录已失效")
			return
		}
		ctx := context.WithValue(r.Context(), keyUser, UserCtx{ID: claims.UserID, Username: claims.Username})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func readToken(r *http.Request) string {
	c, err := r.Cookie(auth.CookieName)
	if err == nil && c.Value != "" {
		return c.Value
	}
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(strings.ToLower(h), "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o := s.cfg.CORSOrigin
		if o != "" {
			w.Header().Set("Access-Control-Allow-Origin", o)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
