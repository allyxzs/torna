package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/allyxzs/torna/internal/restore"
	"github.com/allyxzs/torna/internal/ui"
)

func usage() {
	fmt.Fprintln(os.Stderr, `Torna · ensaie a restauração antes de precisar dela

  torna manifest -out manifesto.json ./pasta-original
  torna verify -manifest manifesto.json [-json relatorio.json] backup.zip
  torna restore -manifest manifesto.json -file caminho/no/zip -out recuperado.txt backup.zip
  torna serve [-addr 127.0.0.1:8743]

Crie o manifesto a partir da pasta original e guarde-o separado do ZIP.`)
}

func execute(args []string) error {
	if len(args) == 0 { usage(); return errors.New("informe um comando") }
	switch args[0] {
	case "manifest":
		f := flag.NewFlagSet("manifest", flag.ContinueOnError)
		out := f.String("out", "manifesto.json", "caminho do manifesto")
		if err := f.Parse(args[1:]); err != nil { return err }
		if f.NArg() != 1 { return errors.New("informe a pasta original") }
		m, err := restore.BuildManifest(f.Arg(0))
		if err != nil { return err }
		handle, err := os.OpenFile(*out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil { return err }
		err = restore.WriteManifest(handle, m)
		closeErr := handle.Close()
		if err != nil || closeErr != nil { os.Remove(*out); if err != nil { return err }; return closeErr }
		fmt.Printf("Manifesto criado: %s · %d arquivos\n", *out, len(m.Files))
		return nil
	case "verify":
		f := flag.NewFlagSet("verify", flag.ContinueOnError)
		manifest := f.String("manifest", "", "manifesto gerado a partir da pasta original")
		out := f.String("json", "", "salvar relatório JSON")
		if err := f.Parse(args[1:]); err != nil { return err }
		if *manifest == "" || f.NArg() != 1 { return errors.New("informe -manifest e um ZIP") }
		m, err := restore.ReadManifestFile(*manifest)
		if err != nil { return err }
		report, err := restore.Verify(f.Arg(0), m)
		if err != nil { return err }
		if *out != "" {
			b, err := json.MarshalIndent(report, "", "  ")
			if err != nil { return err }
			if err := os.WriteFile(*out, append(b, '\n'), 0600); err != nil { return err }
		}
		fmt.Printf("%s · %d/%d arquivos verificados\n", strings.ToUpper(report.Status), report.Verified, report.Expected)
		for _, check := range report.Checks { if check.Status != "verified" { fmt.Printf("  %s: %s (%s)\n", check.Status, check.Path, check.Detail) } }
		if report.Status != "ok" { return errors.New("ensaio de restauração falhou") }
		return nil
	case "restore":
		f := flag.NewFlagSet("restore", flag.ContinueOnError)
		manifest := f.String("manifest", "", "manifesto separado do ZIP")
		name := f.String("file", "", "caminho relativo dentro do ZIP")
		out := f.String("out", "", "destino novo; não sobrescreve")
		if err := f.Parse(args[1:]); err != nil { return err }
		if *manifest == "" || *name == "" || *out == "" || f.NArg() != 1 { return errors.New("informe -manifest, -file, -out e ZIP") }
		m, err := restore.ReadManifestFile(*manifest)
		if err != nil { return err }
		if err := restore.RestoreOne(f.Arg(0), m, *name, *out); err != nil { return err }
		fmt.Printf("Recuperado e verificado: %s -> %s\n", *name, *out)
		return nil
	case "serve":
		f := flag.NewFlagSet("serve", flag.ContinueOnError)
		addr := f.String("addr", "127.0.0.1:8743", "endereço local")
		if err := f.Parse(args[1:]); err != nil { return err }
		if f.NArg() != 0 { return errors.New("argumentos inesperados") }
		if !strings.HasPrefix(*addr, "127.0.0.1:") && !strings.HasPrefix(*addr, "localhost:") { return errors.New("painel deve escutar apenas em localhost") }
		server := &http.Server{Addr: *addr, Handler: ui.Handler(), ReadHeaderTimeout: 5*time.Second, ReadTimeout: 2*time.Minute, WriteTimeout: 3*time.Minute, IdleTimeout: 30*time.Second}
		log.Printf("Torna em http://%s", *addr)
		return server.ListenAndServe()
	case "help", "-h", "--help":
		usage(); return nil
	default:
		usage(); return fmt.Errorf("comando desconhecido: %s", filepath.Base(args[0]))
	}
}

func main() {
	if err := execute(os.Args[1:]); err != nil { fmt.Fprintln(os.Stderr, "erro:", err); os.Exit(1) }
}
