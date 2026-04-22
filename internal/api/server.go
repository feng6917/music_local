package api

import (
	"encoding/json"
	"errors"
	"log"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"zhst_self/music_local/internal/auth"
	"zhst_self/music_local/internal/config"
	"zhst_self/music_local/internal/db"
	"zhst_self/music_local/internal/scanner"
	"zhst_self/music_local/internal/tags"
)

type Server struct {
	cfg   config.Config
	store *db.Store
}

func New(cfg config.Config, store *db.Store) http.Handler {
	s := &Server{cfg: cfg, store: store}
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(60 * time.Second))
	r.Use(s.cors)

	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Post("/api/auth/register", s.handleRegister)
	r.Post("/api/auth/login", s.handleLogin)
	r.Post("/api/auth/logout", s.handleLogout)
	r.Get("/api/tags", s.handleTags)

	r.Group(func(r chi.Router) {
		r.Use(s.withAuth)
		r.Get("/api/me", s.handleMe)
		r.Get("/api/tracks", s.handleTracks)
		r.Get("/api/tracks/{id}", s.handleTrackOne)
		r.Get("/api/playlist", s.handlePlaylist)
		r.Get("/api/tracks/{id}/stream", s.handleStream)
		r.Post("/api/tracks/{id}/like", s.handleLike)
		r.Delete("/api/tracks/{id}/like", s.handleUnlike)
	})

	root := filepath.Clean(s.cfg.WebDist)
	r.Get("/", func(w http.ResponseWriter, req *http.Request) {
		idx := filepath.Join(root, "index.html")
		if _, err := os.Stat(idx); err != nil {
			http.Error(w, "前端未构建：在 music_local/web 执行 npm install && npm run build", http.StatusServiceUnavailable)
			return
		}
		http.ServeFile(w, req, idx)
	})
	r.Get("/{path:*}", func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/api") {
			http.NotFound(w, req)
			return
		}
		rel := strings.TrimPrefix(req.URL.Path, "/")
		if rel == "" {
			http.ServeFile(w, req, filepath.Join(root, "index.html"))
			return
		}
		full := filepath.Join(root, filepath.FromSlash(rel))
		rf := filepath.Clean(root)
		if r2, err := filepath.Rel(rf, filepath.Clean(full)); err != nil || strings.HasPrefix(r2, "..") {
			http.ServeFile(w, req, filepath.Join(root, "index.html"))
			return
		}
		if fi, err := os.Stat(full); err == nil && !fi.IsDir() {
			http.ServeFile(w, req, full)
			return
		}
		idx := filepath.Join(root, "index.html")
		if _, err := os.Stat(idx); err != nil {
			http.Error(w, "前端未构建：在 music_local/web 执行 npm install && npm run build", http.StatusServiceUnavailable)
			return
		}
		http.ServeFile(w, req, idx)
	})

	return r
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		Err(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	u := strings.TrimSpace(body.Username)
	pw := body.Password
	if len(u) < 3 || len(u) > 32 {
		Err(w, http.StatusBadRequest, "用户名长度为 3–32")
		return
	}
	if len(pw) < 8 {
		Err(w, http.StatusBadRequest, "密码至少 8 位")
		return
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		Err(w, http.StatusInternalServerError, "注册失败")
		return
	}
	ctx := r.Context()
	id, err := s.store.CreateUser(ctx, u, hash)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			Err(w, http.StatusConflict, "用户名已存在")
			return
		}
		log.Printf("register: %v", err)
		Err(w, http.StatusInternalServerError, "注册失败")
		return
	}
	s.issueSessionForUser(w, id, u)
	JSON(w, http.StatusCreated, map[string]string{"ok": "true"})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		Err(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	u, hash, err := s.store.UserByUsername(r.Context(), body.Username)
	if err != nil {
		Err(w, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	if !auth.CheckPassword(hash, body.Password) {
		Err(w, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	s.issueSessionForUser(w, u.ID, u.Username)
	JSON(w, http.StatusOK, map[string]string{"ok": "true"})
}

func (s *Server) handleLogout(w http.ResponseWriter, _ *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     auth.CookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	JSON(w, http.StatusOK, map[string]string{"ok": "true"})
}

func (s *Server) issueSessionForUser(w http.ResponseWriter, userID int64, username string) {
	tok, err := auth.Sign(userID, username, s.cfg.JWTSecret, 7*24*time.Hour)
	if err != nil {
		Err(w, http.StatusInternalServerError, "登录失败")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     auth.CookieName,
		Value:    tok,
		Path:     "/",
		MaxAge:   7 * 24 * 3600,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) handleTags(w http.ResponseWriter, _ *http.Request) {
	out := make([]string, len(tags.DataFolders))
	copy(out, tags.DataFolders)
	JSON(w, http.StatusOK, map[string]any{"tags": out})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u, ok := UserFromCtx(r.Context())
	if !ok {
		Err(w, http.StatusUnauthorized, "未登录")
		return
	}
	JSON(w, http.StatusOK, map[string]any{"id": u.ID, "username": u.Username})
}

func (s *Server) handleTrackOne(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromCtx(r.Context())
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id < 1 {
		Err(w, http.StatusBadRequest, "无效曲目")
		return
	}
	tr, err := s.store.TrackByID(r.Context(), id)
	if err != nil {
		Err(w, http.StatusNotFound, "曲目不存在")
		return
	}
	liked, err := s.store.IsLiked(r.Context(), u.ID, id)
	if err != nil {
		Err(w, http.StatusInternalServerError, "查询失败")
		return
	}
	type row struct {
		db.Track
		Liked bool `json:"liked"`
	}
	JSON(w, http.StatusOK, row{Track: tr, Liked: liked})
}

func parseTagFilter(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", true
	}
	if tags.IsKnownFolder(v) {
		return v, true
	}
	return "", false
}

func (s *Server) handleTracks(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromCtx(r.Context())
	q := r.URL.Query().Get("q")
	tag, ok := parseTagFilter(r.URL.Query().Get("tag"))
	if !ok {
		Err(w, http.StatusBadRequest, "tag 须为儿歌、90年代、故事之一，或留空")
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit < 1 || limit > 200 {
		limit = 50
	}
	offset := (page - 1) * limit
	tracks, total, err := s.store.ListTracks(r.Context(), q, tag, offset, limit)
	if err != nil {
		log.Printf("tracks: %v", err)
		Err(w, http.StatusInternalServerError, "查询失败")
		return
	}
	ids := make([]int64, len(tracks))
	for i := range tracks {
		ids[i] = tracks[i].ID
	}
	liked, err := s.store.LikedSet(r.Context(), u.ID, ids)
	if err != nil {
		Err(w, http.StatusInternalServerError, "查询失败")
		return
	}
	type row struct {
		db.Track
		Liked bool `json:"liked"`
	}
	out := make([]row, len(tracks))
	for i := range tracks {
		out[i] = row{Track: tracks[i], Liked: liked[tracks[i].ID]}
	}
	JSON(w, http.StatusOK, map[string]any{
		"items": out,
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

func (s *Server) handlePlaylist(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromCtx(r.Context())
	scope := r.URL.Query().Get("scope")
	if scope == "" {
		scope = "all"
	}
	order := r.URL.Query().Get("order")
	if order == "" {
		order = "sequential"
	}
	tag, ok := parseTagFilter(r.URL.Query().Get("tag"))
	if !ok {
		Err(w, http.StatusBadRequest, "tag 须为儿歌、90年代、故事之一，或留空")
		return
	}
	var ids []int64
	var err error
	switch scope {
	case "liked":
		ids, err = s.store.ListTrackIDsLiked(r.Context(), u.ID, tag)
	case "all":
		ids, err = s.store.ListTrackIDsAll(r.Context(), tag)
	default:
		Err(w, http.StatusBadRequest, "scope 应为 all 或 liked")
		return
	}
	if err != nil {
		Err(w, http.StatusInternalServerError, "查询失败")
		return
	}
	if order == "random" {
		shuffleInt64(ids)
	}
	out := map[string]any{"trackIds": ids, "order": order, "scope": scope, "tag": tag}
	// embed=tracks：一次返回曲目详情 + 喜欢状态，避免前端对每首歌单独 GET /api/tracks/:id
	if strings.TrimSpace(r.URL.Query().Get("embed")) == "tracks" {
		tracks, err := s.store.PlaylistTracksByIDs(r.Context(), u.ID, ids)
		if err != nil {
			log.Printf("playlist embed tracks: %v", err)
			Err(w, http.StatusInternalServerError, "查询失败")
			return
		}
		out["tracks"] = tracks
	}
	JSON(w, http.StatusOK, out)
}

func shuffleInt64(a []int64) {
	rnd := rand.New(rand.NewSource(time.Now().UnixNano()))
	rnd.Shuffle(len(a), func(i, j int) { a[i], a[j] = a[j], a[i] })
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	_, ok := UserFromCtx(r.Context())
	if !ok {
		Err(w, http.StatusUnauthorized, "未登录")
		return
	}
	idStr := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id < 1 {
		Err(w, http.StatusBadRequest, "无效曲目")
		return
	}
	tr, err := s.store.TrackByID(r.Context(), id)
	if err != nil {
		Err(w, http.StatusNotFound, "曲目不存在")
		return
	}
	full, err := scanner.ResolvePath(s.cfg.DataDir, tr.RelPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			Err(w, http.StatusNotFound, "文件不存在")
			return
		}
		Err(w, http.StatusInternalServerError, "读取失败")
		return
	}
	w.Header().Set("Content-Type", scanner.MimeForPath(full))
	http.ServeFile(w, r, full)
}

func (s *Server) handleLike(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromCtx(r.Context())
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id < 1 {
		Err(w, http.StatusBadRequest, "无效曲目")
		return
	}
	if _, err := s.store.TrackByID(r.Context(), id); err != nil {
		Err(w, http.StatusNotFound, "曲目不存在")
		return
	}
	if err := s.store.SetLike(r.Context(), u.ID, id, true); err != nil {
		Err(w, http.StatusInternalServerError, "操作失败")
		return
	}
	JSON(w, http.StatusOK, map[string]bool{"liked": true})
}

func (s *Server) handleUnlike(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromCtx(r.Context())
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id < 1 {
		Err(w, http.StatusBadRequest, "无效曲目")
		return
	}
	if err := s.store.SetLike(r.Context(), u.ID, id, false); err != nil {
		Err(w, http.StatusInternalServerError, "操作失败")
		return
	}
	JSON(w, http.StatusOK, map[string]bool{"liked": false})
}

func decodeJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}
