package restore

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	MaxFiles = 10000
	MaxFileSize int64 = 200 << 20
	MaxTotalSize int64 = 1 << 30
)

type Entry struct {
	Path string `json:"path"`
	Size int64 `json:"size"`
	SHA256 string `json:"sha256"`
}

type Manifest struct {
	Version int `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	Files []Entry `json:"files"`
}

type Check struct {
	Path string `json:"path"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

type Report struct {
	Archive string `json:"archive"`
	CheckedAt time.Time `json:"checked_at"`
	Status string `json:"status"`
	Expected int `json:"expected"`
	Verified int `json:"verified"`
	Checks []Check `json:"checks"`
}

func safeName(name string) bool {
	if name == "" || strings.Contains(name, "\\") || strings.HasPrefix(name, "/") || strings.Contains(name, ":") {
		return false
	}
	clean := strings.TrimSuffix(name, "/")
	return clean != "" && fs.ValidPath(clean) && path.Clean(clean) == clean && filepath.IsLocal(filepath.FromSlash(clean))
}

func hash(r io.Reader) (string, int64, error) {
	h := sha256.New()
	n, err := io.Copy(h, r)
	return hex.EncodeToString(h.Sum(nil)), n, err
}

// BuildManifest hashes a directory tree. Symlinks are rejected so a manifest
// cannot silently refer to files outside the selected directory.
func BuildManifest(root string) (Manifest, error) {
	m := Manifest{Version: 1, CreatedAt: time.Now().UTC(), Files: []Entry{}}
	info, err := os.Lstat(root)
	if err != nil { return Manifest{}, err }
	if !info.IsDir() { return Manifest{}, errors.New("selecione uma pasta original, sem links simbólicos") }
	var total int64
	err = filepath.WalkDir(root, func(full string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil { return walkErr }
		if full == root { return nil }
		if d.Type()&os.ModeSymlink != 0 { return fmt.Errorf("link simbólico não aceito: %s", full) }
		if d.IsDir() { return nil }
		if !d.Type().IsRegular() { return fmt.Errorf("arquivo não regular: %s", full) }
		rel, err := filepath.Rel(root, full)
		if err != nil { return err }
		name := filepath.ToSlash(rel)
		if !safeName(name) { return fmt.Errorf("caminho inválido: %s", name) }
		f, err := os.Open(full)
		if err != nil { return err }
		sum, n, err := hash(io.LimitReader(f, MaxFileSize+1))
		closeErr := f.Close()
		if err != nil { return err }
		if closeErr != nil { return closeErr }
		if n > MaxFileSize { return fmt.Errorf("arquivo excede 200 MiB: %s", name) }
		total += n
		if total > MaxTotalSize { return errors.New("pasta excede 1 GiB") }
		m.Files = append(m.Files, Entry{Path: name, Size: n, SHA256: sum})
		if len(m.Files) > MaxFiles { return errors.New("limite de 10.000 arquivos") }
		return nil
	})
	if err != nil { return Manifest{}, err }
	sort.Slice(m.Files, func(i,j int) bool { return m.Files[i].Path < m.Files[j].Path })
	return m, nil
}

func WriteManifest(w io.Writer, m Manifest) error {
	e := json.NewEncoder(w)
	e.SetIndent("", "  ")
	return e.Encode(m)
}

func ReadManifest(r io.Reader) (Manifest, error) {
	var m Manifest
	d := json.NewDecoder(io.LimitReader(r, 4<<20))
	d.DisallowUnknownFields()
	if err := d.Decode(&m); err != nil { return m, fmt.Errorf("manifesto inválido: %w", err) }
	var trailing any
	if err := d.Decode(&trailing); err != io.EOF { return m, errors.New("dados extras no manifesto") }
	if m.Version != 1 || len(m.Files) > MaxFiles { return m, errors.New("versão ou quantidade de arquivos inválida") }
	seen := map[string]bool{}
	for _, e := range m.Files {
		if !safeName(e.Path) || seen[e.Path] || e.Size < 0 || e.Size > MaxFileSize || len(e.SHA256) != 64 {
			return m, fmt.Errorf("entrada inválida no manifesto: %s", e.Path)
		}
		if _, err := hex.DecodeString(e.SHA256); err != nil { return m, fmt.Errorf("hash inválido: %s", e.Path) }
		seen[e.Path] = true
	}
	return m, nil
}

func ReadManifestFile(name string) (Manifest, error) {
	f, err := os.Open(name)
	if err != nil { return Manifest{}, err }
	defer f.Close()
	return ReadManifest(f)
}

func validateArchive(z *zip.ReadCloser) (map[string]*zip.File, error) {
	if len(z.File) > MaxFiles { return nil, errors.New("ZIP excede 10.000 entradas") }
	files := map[string]*zip.File{}
	var total int64
	for _, f := range z.File {
		if !safeName(f.Name) { return nil, fmt.Errorf("caminho inseguro no ZIP: %s", f.Name) }
		if f.Mode()&os.ModeSymlink != 0 || (!f.FileInfo().IsDir() && !f.Mode().IsRegular()) {
			return nil, fmt.Errorf("entrada não regular no ZIP: %s", f.Name)
		}
		if f.FileInfo().IsDir() { continue }
		if _, ok := files[f.Name]; ok { return nil, fmt.Errorf("entrada duplicada no ZIP: %s", f.Name) }
		if f.UncompressedSize64 > uint64(MaxFileSize) { return nil, fmt.Errorf("arquivo excede 200 MiB: %s", f.Name) }
		total += int64(f.UncompressedSize64)
		if total > MaxTotalSize { return nil, errors.New("ZIP excede 1 GiB descompactado") }
		files[f.Name] = f
	}
	return files, nil
}

func extractVerified(f *zip.File, root string) (string, int64, error) {
	target := filepath.Join(root, filepath.FromSlash(f.Name))
	rel, err := filepath.Rel(root, target)
	if err != nil || !filepath.IsLocal(rel) { return "", 0, fmt.Errorf("destino fora da área temporária: %s", f.Name) }
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil { return "", 0, err }
	in, err := f.Open()
	if err != nil { return "", 0, err }
	defer in.Close()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil { return "", 0, err }
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(out, h), io.LimitReader(in, MaxFileSize+1))
	closeErr := out.Close()
	if copyErr != nil { return "", n, copyErr }
	if closeErr != nil { return "", n, closeErr }
	if n > MaxFileSize || n != int64(f.UncompressedSize64) { return "", n, errors.New("tamanho descompactado inesperado") }
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// Verify rehearses extraction to a private temporary directory and removes it
// after comparing every file with a separately created manifest.
func Verify(archive string, m Manifest) (Report, error) {
	report := Report{Archive: filepath.Base(archive), CheckedAt: time.Now().UTC(), Status: "ok", Expected: len(m.Files), Checks: []Check{}}
	z, err := zip.OpenReader(archive)
	if err != nil { return report, err }
	defer z.Close()
	files, err := validateArchive(z)
	if err != nil { return report, err }
	root, err := os.MkdirTemp("", "torna-restore-*")
	if err != nil { return report, err }
	defer os.RemoveAll(root)
	expected := map[string]Entry{}
	for _, e := range m.Files { expected[e.Path] = e }
	for _, e := range m.Files {
		f, ok := files[e.Path]
		if !ok { report.Checks = append(report.Checks, Check{Path:e.Path, Status:"missing", Detail:"ausente no ZIP"}); report.Status = "failed"; continue }
		sum, n, err := extractVerified(f, root)
		if err != nil { report.Checks = append(report.Checks, Check{Path:e.Path, Status:"corrupt", Detail:err.Error()}); report.Status = "failed"; continue }
		if n != e.Size || !strings.EqualFold(sum, e.SHA256) { report.Checks = append(report.Checks, Check{Path:e.Path, Status:"changed", Detail:"tamanho ou SHA-256 diferente"}); report.Status = "failed"; continue }
		report.Verified++
		report.Checks = append(report.Checks, Check{Path:e.Path, Status:"verified"})
	}
	for name := range files { if _, ok := expected[name]; !ok { report.Checks = append(report.Checks, Check{Path:name, Status:"extra", Detail:"fora do manifesto"}); report.Status = "failed" } }
	sort.Slice(report.Checks, func(i,j int) bool { return report.Checks[i].Path < report.Checks[j].Path })
	return report, nil
}

// RestoreOne refuses to replace an existing destination and only copies bytes
// after validating the selected file against the manifest.
func RestoreOne(archive string, m Manifest, name, destination string) error {
	if !safeName(name) { return errors.New("nome de arquivo inválido") }
	var expected *Entry
	for i := range m.Files { if m.Files[i].Path == name { expected = &m.Files[i]; break } }
	if expected == nil { return errors.New("arquivo ausente no manifesto") }
	z, err := zip.OpenReader(archive)
	if err != nil { return err }
	defer z.Close()
	files, err := validateArchive(z)
	if err != nil { return err }
	f, ok := files[name]
	if !ok { return errors.New("arquivo ausente no ZIP") }
	root, err := os.MkdirTemp("", "torna-restore-*")
	if err != nil { return err }
	defer os.RemoveAll(root)
	sum, n, err := extractVerified(f, root)
	if err != nil { return err }
	if n != expected.Size || !strings.EqualFold(sum, expected.SHA256) { return errors.New("arquivo não corresponde ao manifesto") }
	if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil { return err }
	in, err := os.Open(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil { return err }
	defer in.Close()
	out, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil { return err }
	_, err = io.Copy(out, in)
	closeErr := out.Close()
	if err != nil { os.Remove(destination); return err }
	if closeErr != nil { os.Remove(destination); return closeErr }
	return nil
}
