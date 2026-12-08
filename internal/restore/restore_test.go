package restore

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func makeZip(t *testing.T, files map[string]string) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "backup.zip")
	f, err := os.Create(name)
	if err != nil { t.Fatal(err) }
	w := zip.NewWriter(f)
	for path, content := range files {
		item, err := w.Create(path)
		if err != nil { t.Fatal(err) }
		if _, err := item.Write([]byte(content)); err != nil { t.Fatal(err) }
	}
	if err := w.Close(); err != nil { t.Fatal(err) }
	if err := f.Close(); err != nil { t.Fatal(err) }
	return name
}

func TestManifestVerifyAndRestore(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root,"docs"),0700); err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(root,"docs","a.txt"),[]byte("conteúdo original"),0600); err != nil { t.Fatal(err) }
	m, err := BuildManifest(root)
	if err != nil { t.Fatal(err) }
	var data bytes.Buffer
	if err := WriteManifest(&data,m); err != nil { t.Fatal(err) }
	m, err = ReadManifest(&data)
	if err != nil { t.Fatal(err) }
	z := makeZip(t,map[string]string{"docs/a.txt":"conteúdo original"})
	report, err := Verify(z,m)
	if err != nil || report.Status != "ok" || report.Verified != 1 { t.Fatalf("report=%+v err=%v",report,err) }
	out := filepath.Join(t.TempDir(),"recovered.txt")
	if err := RestoreOne(z,m,"docs/a.txt",out); err != nil { t.Fatal(err) }
	b, err := os.ReadFile(out)
	if err != nil || string(b) != "conteúdo original" { t.Fatalf("restored=%q err=%v",b,err) }
	if err := RestoreOne(z,m,"docs/a.txt",out); err == nil { t.Fatal("must not overwrite destination") }
}

func TestMissingChangedExtraAndTraversal(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root,"a.txt"),[]byte("original"),0600); err != nil { t.Fatal(err) }
	m, err := BuildManifest(root)
	if err != nil { t.Fatal(err) }
	for _, sample := range []map[string]string{
		{"extra.txt":"extra"},
		{"a.txt":"alterado","extra.txt":"extra"},
	} {
		report, err := Verify(makeZip(t,sample),m)
		if err != nil || report.Status != "failed" || report.Verified != 0 { t.Fatalf("report=%+v err=%v",report,err) }
	}
	outside := filepath.Join(t.TempDir(),"outside.txt")
	bad := makeZip(t,map[string]string{"../outside.txt":"invasão"})
	if _, err := Verify(bad,m); err == nil { t.Fatal("path traversal accepted") }
	if _, err := os.Stat(outside); !os.IsNotExist(err) { t.Fatal("file written outside temporary directory") }
	if err := RestoreOne(makeZip(t,map[string]string{"a.txt":"alterado"}),m,"a.txt",filepath.Join(t.TempDir(),"restored.txt")); err == nil { t.Fatal("changed file restored") }
}

func TestManifestRejectsDuplicateAndUnsafePaths(t *testing.T) {
	for _, name := range []string{"../oops", "/abs", "a\\b", "a/./b"} { if safeName(name) { t.Fatalf("accepted %q",name) } }
	bad := `{"version":1,"files":[{"path":"a","size":0,"sha256":"`+string(bytes.Repeat([]byte{'0'},64))+`"},{"path":"a","size":0,"sha256":"`+string(bytes.Repeat([]byte{'0'},64))+`"}]}`
	if _, err := ReadManifest(bytes.NewBufferString(bad)); err == nil { t.Fatal("duplicate manifest accepted") }
}
