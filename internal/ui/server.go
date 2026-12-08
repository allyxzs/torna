package ui

import (
	"embed"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/allyxzs/torna/internal/restore"
)

//go:embed web/*
var assets embed.FS

func originAllowed(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" { return true }
	u, err := url.Parse(origin)
	return err == nil && u.Scheme == "http" && u.Host == r.Host
}

func jsonError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func Handler() http.Handler {
	mux := http.NewServeMux()
	webFS, _ := fs.Sub(assets, "web")
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" { http.NotFound(w,r); return }
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		b, err := assets.ReadFile("web/index.html")
		if err != nil { http.Error(w,"interface indisponível",500); return }
		_, _ = w.Write(b)
	})
	mux.Handle("GET /assets/", http.StripPrefix("/assets/", http.FileServer(http.FS(webFS))))
	mux.HandleFunc("POST /api/verify", func(w http.ResponseWriter, r *http.Request) {
		if !originAllowed(r) { jsonError(w,403,"origem não autorizada"); return }
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data;") { jsonError(w,415,"envie ZIP e manifesto em multipart"); return }
		r.Body = http.MaxBytesReader(w,r.Body,64<<20)
		if err := r.ParseMultipartForm(8<<20); err != nil { jsonError(w,413,"envio inválido ou acima de 64 MiB"); return }
		defer r.MultipartForm.RemoveAll()
		zipFile, zipHeader, err := r.FormFile("archive")
		if err != nil { jsonError(w,400,"selecione o ZIP"); return }
		defer zipFile.Close()
		if !strings.EqualFold(filepath.Ext(zipHeader.Filename), ".zip") { jsonError(w,415,"o backup deve ser .zip"); return }
		manifestFile, _, err := r.FormFile("manifest")
		if err != nil { jsonError(w,400,"selecione o manifesto JSON"); return }
		defer manifestFile.Close()
		m, err := restore.ReadManifest(io.LimitReader(manifestFile,4<<20))
		if err != nil { jsonError(w,422,err.Error()); return }
		root, err := os.MkdirTemp("", "torna-upload-*")
		if err != nil { jsonError(w,500,"falha ao criar área temporária"); return }
		defer os.RemoveAll(root)
		zipPath := filepath.Join(root,"backup.zip")
		out, err := os.OpenFile(zipPath,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
		if err != nil { jsonError(w,500,"falha ao armazenar o ZIP temporariamente"); return }
		_, err = io.Copy(out,zipFile)
		closeErr := out.Close()
		if err != nil || closeErr != nil { jsonError(w,500,"falha ao ler ZIP"); return }
		report, err := restore.Verify(zipPath,m)
		if err != nil { jsonError(w,422,err.Error()); return }
		report.Archive = filepath.Base(zipHeader.Filename)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(report)
	})
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","version":"0.1.0"}`))
	})
	return mux
}

