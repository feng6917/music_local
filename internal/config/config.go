package config

import (
	"log"
	"os"
	"path/filepath"
)

type Config struct {
	Addr       string
	DataDir    string
	DBPath     string
	WebDist    string
	JWTSecret  string
	CORSOrigin string
}

func Load() Config {
	wd, _ := os.Getwd()
	dataDir := env("MUSIC_DATA_DIR", filepath.Join(wd, "data"))
	dbPath := env("MUSIC_DB_PATH", filepath.Join(wd, "music.db"))
	webDist := env("MUSIC_WEB_DIST", filepath.Join(wd, "web", "dist"))
	addr := env("MUSIC_ADDR", ":8787")
	cors := env("MUSIC_CORS_ORIGIN", "http://localhost:5173")
	secret := env("MUSIC_JWT_SECRET", "")
	if secret == "" {
		secret = "music-local-dev-secret-change-me"
		log.Printf("warning: MUSIC_JWT_SECRET not set; using a fixed dev default (set in production)")
	}
	return Config{
		Addr:       addr,
		DataDir:    dataDir,
		DBPath:     dbPath,
		WebDist:    webDist,
		JWTSecret:  secret,
		CORSOrigin: cors,
	}
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
