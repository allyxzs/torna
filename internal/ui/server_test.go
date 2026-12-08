package ui

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/allyxzs/torna/internal/restore"
)

func TestVerifyUpload(t *testing.T) {
	var zipped bytes.Buffer
	z := zip.NewWriter(&zipped)
	f, err := z.Create("notes.txt")
	if err != nil { t.Fatal(err) }
	if _, err := f.Write([]byte("olá")); err != nil { t.Fatal(err) }
	if err := z.Close(); err != nil { t.Fatal(err) }
	var body bytes.Buffer
	multi := multipart.NewWriter(&body)
	part, _ := multi.CreateFormFile("archive", "backup.zip")
	_, _ = part.Write(zipped.Bytes())
	part, _ = multi.CreateFormFile("manifest", "manifest.json")
	// An intentionally mismatched SHA still exercises the real upload and report.
	m := restore.Manifest{Version:1,Files:[]restore.Entry{{Path:"notes.txt",Size:3,SHA256:"0000000000000000000000000000000000000000000000000000000000000000"}}}
	_ = json.NewEncoder(part).Encode(m)
	if err := multi.Close(); err != nil { t.Fatal(err) }
	r := httptest.NewRequest(http.MethodPost,"http://127.0.0.1:8743/api/verify",&body)
	r.Header.Set("Content-Type",multi.FormDataContentType())
	w := httptest.NewRecorder()
	Handler().ServeHTTP(w,r)
	if w.Code != 200 { t.Fatalf("status=%d body=%s",w.Code,w.Body.String()) }
	var report restore.Report
	if err := json.Unmarshal(w.Body.Bytes(),&report); err != nil { t.Fatal(err) }
	if report.Status != "failed" || report.Checks[0].Status != "changed" { t.Fatalf("report=%+v",report) }
	r2 := httptest.NewRequest(http.MethodPost,"http://127.0.0.1:8743/api/verify",bytes.NewReader(body.Bytes()))
	r2.Header.Set("Content-Type",multi.FormDataContentType())
	r2.Header.Set("Origin","https://another.example")
	w2 := httptest.NewRecorder(); Handler().ServeHTTP(w2,r2)
	if w2.Code != 403 { t.Fatalf("cross-origin status=%d",w2.Code) }
}
