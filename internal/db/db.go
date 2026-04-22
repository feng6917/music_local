package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	DB *sql.DB
}

func Open(path string) (*Store, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)", path)
	d, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	d.SetMaxOpenConns(1)
	s := &Store{DB: d}
	if err := s.migrate(); err != nil {
		_ = d.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.DB.Close() }

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT NOT NULL UNIQUE COLLATE NOCASE,
			password_hash TEXT NOT NULL,
			created_at INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS tracks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			rel_path TEXT NOT NULL UNIQUE,
			title TEXT NOT NULL DEFAULT '',
			artist TEXT NOT NULL DEFAULT '',
			album TEXT NOT NULL DEFAULT '',
			tag TEXT NOT NULL DEFAULT '',
			duration_ms INTEGER NOT NULL DEFAULT 0,
			size_bytes INTEGER NOT NULL DEFAULT 0,
			mtime_unix INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_tracks_title ON tracks(title)`,
		`CREATE INDEX IF NOT EXISTS idx_tracks_artist ON tracks(artist)`,
		`CREATE INDEX IF NOT EXISTS idx_tracks_tag ON tracks(tag)`,
		`CREATE TABLE IF NOT EXISTS likes (
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			track_id INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
			created_at INTEGER NOT NULL,
			PRIMARY KEY (user_id, track_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_likes_user ON likes(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_likes_user_created ON likes(user_id, created_at)`,
	}
	for _, q := range stmts {
		if _, err := s.DB.Exec(q); err != nil {
			return err
		}
	}
	if _, err := s.DB.Exec(`ALTER TABLE tracks ADD COLUMN tag TEXT NOT NULL DEFAULT ''`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	return nil
}

func (s *Store) ResetAllTrackTags(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE tracks SET tag = ''`)
	return err
}

type User struct {
	ID        int64
	Username  string
	CreatedAt time.Time
}

func (s *Store) CreateUser(ctx context.Context, username, passwordHash string) (int64, error) {
	now := time.Now().Unix()
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO users (username, password_hash, created_at) VALUES (?, ?, ?)`,
		strings.TrimSpace(username), passwordHash, now,
	)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	return id, err
}

func (s *Store) UserByUsername(ctx context.Context, username string) (User, string, error) {
	var u User
	var hash string
	var created int64
	err := s.DB.QueryRowContext(ctx,
		`SELECT id, username, password_hash, created_at FROM users WHERE username = ? COLLATE NOCASE`,
		strings.TrimSpace(username),
	).Scan(&u.ID, &u.Username, &hash, &created)
	if err != nil {
		return User{}, "", err
	}
	u.CreatedAt = time.Unix(created, 0)
	return u, hash, nil
}

func (s *Store) UserByID(ctx context.Context, id int64) (User, error) {
	var u User
	var created int64
	err := s.DB.QueryRowContext(ctx,
		`SELECT id, username, created_at FROM users WHERE id = ?`, id,
	).Scan(&u.ID, &u.Username, &created)
	if err != nil {
		return User{}, err
	}
	u.CreatedAt = time.Unix(created, 0)
	return u, nil
}

type Track struct {
	ID         int64  `json:"id"`
	RelPath    string `json:"relPath"`
	Title      string `json:"title"`
	Artist     string `json:"artist"`
	Album      string `json:"album"`
	Tag        string `json:"tag"`
	DurationMs int64  `json:"durationMs"`
}

// TrackWithLike is a track row plus per-user like state for API payloads.
type TrackWithLike struct {
	Track
	Liked bool `json:"liked"`
}

func (s *Store) UpsertTrack(ctx context.Context, relPath, title, artist, album, tag string, durationMs, sizeBytes, mtimeUnix int64) (int64, error) {
	now := time.Now().Unix()
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO tracks (rel_path, title, artist, album, tag, duration_ms, size_bytes, mtime_unix, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(rel_path) DO UPDATE SET
			title = excluded.title,
			artist = excluded.artist,
			album = excluded.album,
			tag = excluded.tag,
			duration_ms = excluded.duration_ms,
			size_bytes = excluded.size_bytes,
			mtime_unix = excluded.mtime_unix,
			updated_at = excluded.updated_at
	`, relPath, title, artist, album, tag, durationMs, sizeBytes, mtimeUnix, now, now)
	if err != nil {
		return 0, err
	}
	var tid int64
	err = s.DB.QueryRowContext(ctx, `SELECT id FROM tracks WHERE rel_path = ?`, relPath).Scan(&tid)
	return tid, err
}

func (s *Store) TrackByID(ctx context.Context, id int64) (Track, error) {
	var t Track
	err := s.DB.QueryRowContext(ctx,
		`SELECT id, rel_path, title, artist, album, tag, duration_ms FROM tracks WHERE id = ?`, id,
	).Scan(&t.ID, &t.RelPath, &t.Title, &t.Artist, &t.Album, &t.Tag, &t.DurationMs)
	return t, err
}

func (s *Store) ListTracks(ctx context.Context, q, tag string, offset, limit int) ([]Track, int, error) {
	q = strings.TrimSpace(q)
	tag = strings.TrimSpace(tag)
	var rows *sql.Rows
	var err error
	var total int
	scanRow := func(rows *sql.Rows) ([]Track, error) {
		var out []Track
		for rows.Next() {
			var t Track
			if err := rows.Scan(&t.ID, &t.RelPath, &t.Title, &t.Artist, &t.Album, &t.Tag, &t.DurationMs); err != nil {
				return nil, err
			}
			out = append(out, t)
		}
		return out, rows.Err()
	}
	if q == "" && tag == "" {
		err = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM tracks`).Scan(&total)
		if err != nil {
			return nil, 0, err
		}
		rows, err = s.DB.QueryContext(ctx,
			`SELECT id, rel_path, title, artist, album, tag, duration_ms FROM tracks
			 ORDER BY tag COLLATE NOCASE, artist COLLATE NOCASE, title COLLATE NOCASE LIMIT ? OFFSET ?`,
			limit, offset,
		)
	} else if q == "" && tag != "" {
		err = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM tracks WHERE tag = ?`, tag).Scan(&total)
		if err != nil {
			return nil, 0, err
		}
		rows, err = s.DB.QueryContext(ctx,
			`SELECT id, rel_path, title, artist, album, tag, duration_ms FROM tracks WHERE tag = ?
			 ORDER BY artist COLLATE NOCASE, title COLLATE NOCASE LIMIT ? OFFSET ?`,
			tag, limit, offset,
		)
	} else if q != "" && tag == "" {
		pat := "%" + q + "%"
		err = s.DB.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM tracks WHERE title LIKE ? ESCAPE '\' OR artist LIKE ? ESCAPE '\' OR album LIKE ? ESCAPE '\'`,
			pat, pat, pat,
		).Scan(&total)
		if err != nil {
			return nil, 0, err
		}
		rows, err = s.DB.QueryContext(ctx,
			`SELECT id, rel_path, title, artist, album, tag, duration_ms FROM tracks
			 WHERE title LIKE ? ESCAPE '\' OR artist LIKE ? ESCAPE '\' OR album LIKE ? ESCAPE '\'
			 ORDER BY artist COLLATE NOCASE, title COLLATE NOCASE LIMIT ? OFFSET ?`,
			pat, pat, pat, limit, offset,
		)
	} else {
		pat := "%" + q + "%"
		err = s.DB.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM tracks WHERE tag = ? AND (title LIKE ? ESCAPE '\' OR artist LIKE ? ESCAPE '\' OR album LIKE ? ESCAPE '\')`,
			tag, pat, pat, pat,
		).Scan(&total)
		if err != nil {
			return nil, 0, err
		}
		rows, err = s.DB.QueryContext(ctx,
			`SELECT id, rel_path, title, artist, album, tag, duration_ms FROM tracks
			 WHERE tag = ? AND (title LIKE ? ESCAPE '\' OR artist LIKE ? ESCAPE '\' OR album LIKE ? ESCAPE '\')
			 ORDER BY artist COLLATE NOCASE, title COLLATE NOCASE LIMIT ? OFFSET ?`,
			tag, pat, pat, pat, limit, offset,
		)
	}
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out, err := scanRow(rows)
	return out, total, err
}

func (s *Store) ListTrackIDsLiked(ctx context.Context, userID int64, tag string) ([]int64, error) {
	tag = strings.TrimSpace(tag)
	var rows *sql.Rows
	var err error
	if tag == "" {
		rows, err = s.DB.QueryContext(ctx,
			`SELECT t.id FROM tracks t
			 INNER JOIN likes l ON l.track_id = t.id AND l.user_id = ?
			 ORDER BY l.created_at DESC`, userID)
	} else {
		rows, err = s.DB.QueryContext(ctx,
			`SELECT t.id FROM tracks t
			 INNER JOIN likes l ON l.track_id = t.id AND l.user_id = ?
			 WHERE t.tag = ?
			 ORDER BY l.created_at DESC`, userID, tag)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// PlaylistTracksByIDs loads full track rows and like flags for the given IDs in the same order,
// using batched SELECT + one LikedSet (chunked IN), avoiding N+1 queries.
func (s *Store) PlaylistTracksByIDs(ctx context.Context, userID int64, ids []int64) ([]TrackWithLike, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	byID := make(map[int64]Track, len(ids))
	const chunk = 400
	for i := 0; i < len(ids); i += chunk {
		j := min(i+chunk, len(ids))
		sub := ids[i:j]
		placeholders := strings.Repeat("?,", len(sub))
		placeholders = strings.TrimSuffix(placeholders, ",")
		args := make([]any, len(sub))
		for k, id := range sub {
			args[k] = id
		}
		q := `SELECT id, rel_path, title, artist, album, tag, duration_ms FROM tracks WHERE id IN (` + placeholders + `)`
		rows, err := s.DB.QueryContext(ctx, q, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var t Track
			if err := rows.Scan(&t.ID, &t.RelPath, &t.Title, &t.Artist, &t.Album, &t.Tag, &t.DurationMs); err != nil {
				_ = rows.Close()
				return nil, err
			}
			byID[t.ID] = t
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}
	liked, err := s.LikedSet(ctx, userID, ids)
	if err != nil {
		return nil, err
	}
	out := make([]TrackWithLike, 0, len(ids))
	for _, id := range ids {
		if t, ok := byID[id]; ok {
			out = append(out, TrackWithLike{Track: t, Liked: liked[id]})
		}
	}
	return out, nil
}

func (s *Store) ListTrackIDsAll(ctx context.Context, tag string) ([]int64, error) {
	tag = strings.TrimSpace(tag)
	var rows *sql.Rows
	var err error
	if tag == "" {
		rows, err = s.DB.QueryContext(ctx,
			`SELECT id FROM tracks ORDER BY tag COLLATE NOCASE, artist COLLATE NOCASE, title COLLATE NOCASE`)
	} else {
		rows, err = s.DB.QueryContext(ctx,
			`SELECT id FROM tracks WHERE tag = ? ORDER BY artist COLLATE NOCASE, title COLLATE NOCASE`, tag)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) SetLike(ctx context.Context, userID, trackID int64, on bool) error {
	if on {
		_, err := s.DB.ExecContext(ctx,
			`INSERT INTO likes (user_id, track_id, created_at) VALUES (?, ?, ?)
			 ON CONFLICT(user_id, track_id) DO NOTHING`,
			userID, trackID, time.Now().Unix(),
		)
		return err
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM likes WHERE user_id = ? AND track_id = ?`, userID, trackID)
	return err
}

func (s *Store) IsLiked(ctx context.Context, userID, trackID int64) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM likes WHERE user_id = ? AND track_id = ?`, userID, trackID,
	).Scan(&n)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *Store) LikedSet(ctx context.Context, userID int64, ids []int64) (map[int64]bool, error) {
	if len(ids) == 0 {
		return map[int64]bool{}, nil
	}
	// SQLite variable limit — chunk
	out := make(map[int64]bool, len(ids))
	const chunk = 400
	for i := 0; i < len(ids); i += chunk {
		j := i + chunk
		if j > len(ids) {
			j = len(ids)
		}
		sub := ids[i:j]
		placeholders := strings.Repeat("?,", len(sub))
		placeholders = strings.TrimSuffix(placeholders, ",")
		args := make([]any, 0, len(sub)+1)
		args = append(args, userID)
		for _, id := range sub {
			args = append(args, id)
		}
		q := `SELECT track_id FROM likes WHERE user_id = ? AND track_id IN (` + placeholders + `)`
		rows, err := s.DB.QueryContext(ctx, q, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var tid int64
			if err := rows.Scan(&tid); err != nil {
				rows.Close()
				return nil, err
			}
			out[tid] = true
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}
	return out, nil
}
