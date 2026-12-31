package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"io/fs"
	"log"
	"net/http"
	"openwallet/apps/web"
	"openwallet/internal/wallet"
	"openwallet/migrations"
	"os"
	"strings"
	"time"
	_ "time/tzdata"
)

func main() {
	ctx := context.Background()
	if len(os.Args) == 2 && os.Args[1] == "health" {
		res, err := http.Get("http://localhost:8080/health")
		if err != nil || res.StatusCode != 200 {
			os.Exit(1)
		}
		res.Body.Close()
		return
	}
	cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal("Invalid database configuration")
	}
	if path := os.Getenv("PGPASSWORD_FILE"); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			log.Fatal(err)
		}
		cfg.ConnConfig.Password = strings.TrimSpace(string(data))
	}
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		log.Fatal("Database connection failed")
	}
	defer db.Close()
	if err = migrations.Run(ctx, db); err != nil {
		log.Fatal(err)
	}
	if len(os.Args) > 1 {
		switch {
		case os.Args[1] == "bootstrap" && len(os.Args) == 2:
			code, err := wallet.Bootstrap(ctx, db)
			if err != nil {
				log.Fatal(err)
			}
			fmt.Println(code)
		case os.Args[1] == "export" && len(os.Args) == 4:
			if err := wallet.Export(ctx, db, os.Stdout, os.Args[2], os.Args[3]); err != nil {
				log.Fatal(err)
			}
		default:
			log.Fatal("usage: wallet [bootstrap|health|export SPACE csv|xlsx]")
		}
		return
	}
	assets, err := fs.Sub(web.Assets, "dist")
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServerFS(assets))
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		if db.Ping(r.Context()) != nil {
			w.WriteHeader(503)
		}
	})
	mux.Handle("/api/v1/", http.StripPrefix("/api/v1", wallet.Handler(db)))
	go wallet.Refresh(ctx, db)
	go wallet.RefreshNews(ctx)
	go wallet.SyncScalable(ctx, db)
	srv := http.Server{Addr: ":8080", Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	}), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 90 * time.Second}
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
