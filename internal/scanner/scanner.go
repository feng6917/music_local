package scanner

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"zhst_self/music_local/internal/db"
	"zhst_self/music_local/internal/tags"
)

var audioExts = map[string]struct{}{
	".mp3": {}, ".flac": {}, ".m4a": {}, ".ogg": {}, ".opus": {}, ".wav": {},
}

// TagForRelPath 根据相对路径首级目录是否为已知标签目录返回标签，否则为空。
func TagForRelPath(rel string) string {
	rel = filepath.ToSlash(strings.TrimSpace(rel))
	i := strings.Index(rel, "/")
	if i <= 0 {
		return ""
	}
	prefix := rel[:i]
	if tags.IsKnownFolder(prefix) {
		return prefix
	}
	return ""
}

func Scan(ctx context.Context, dataDir string, store *db.Store) (int, error) {
	if err := store.ResetAllTrackTags(ctx); err != nil {
		return 0, err
	}
	var n int
	err := filepath.WalkDir(dataDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		ext := strings.ToLower(filepath.Ext(path))
		if _, ok := audioExts[ext]; !ok {
			return nil
		}
		rel, err := filepath.Rel(dataDir, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		info, err := d.Info()
		if err != nil {
			return nil
		}
		title := strings.TrimSuffix(filepath.Base(rel), ext)
		tag := TagForRelPath(rel)
		_, err = store.UpsertTrack(ctx, rel, title, "", "", tag, 0, info.Size(), info.ModTime().Unix())
		if err != nil {
			log.Printf("scanner: skip %s: %v", rel, err)
			return nil
		}
		n++
		return nil
	})
	return n, err
}

// ResolvePath returns an absolute file path under dataDir or an error if unsafe or missing.
func ResolvePath(dataDir, relPath string) (string, error) {
	clean := filepath.Clean(relPath)
	if clean == "." || strings.HasPrefix(clean, "..") {
		return "", os.ErrNotExist
	}
	full := filepath.Join(dataDir, filepath.FromSlash(relPath))
	base := filepath.Clean(dataDir)
	fullClean := filepath.Clean(full)
	relCheck, err := filepath.Rel(base, fullClean)
	if err != nil || strings.HasPrefix(relCheck, "..") {
		return "", os.ErrNotExist
	}
	st, err := os.Stat(full)
	if err != nil {
		return "", err
	}
	if st.IsDir() {
		return "", os.ErrNotExist
	}
	return full, nil
}

// MimeForPath returns a Content-Type guess from the file extension.
func MimeForPath(path string) string {
	return mimeForExt(strings.ToLower(filepath.Ext(path)))
}

func mimeForExt(ext string) string {
	switch ext {
	case ".mp3":
		return "audio/mpeg"
	case ".flac":
		return "audio/flac"
	case ".m4a":
		return "audio/mp4"
	case ".ogg", ".opus":
		return "audio/ogg"
	case ".wav":
		return "audio/wav"
	default:
		return "application/octet-stream"
	}
}

func LogScan(dataDir string, n int, d time.Duration) {
	log.Printf("music scan: indexed %d file(s) under %s in %s", n, dataDir, d.Round(time.Millisecond))
}
