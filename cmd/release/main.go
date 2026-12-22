// Command release makes the release key and signs update files. It runs on the
// developer's computer only; the key it makes never goes into the repository.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"derslik/internal/release"
)

const usage = `Kullanım:
  release anahtar <yol>
      Yayın anahtarını oluşturur, açık anahtarı yazar. Var olan anahtarın üzerine yazmaz.
  release paketle -key <yol> -version <x.y.z> -mode <production|development> -in <kurulum.exe> -out <dosya>
      Kurulum dosyasını imzalı güncelleme dosyası yapar.
  release liste -key <yol> -version <x.y.z> -url <https://…/> [-notes <metin>] -dir <klasör> <dosya>...
      Klasördeki dosyalar için Wails standardında SHA256SUMS ve imzalı manifest.json yazar.
`

func main() {
	if len(os.Args) < 2 {
		fail(nil)
	}
	switch os.Args[1] {
	case "anahtar":
		if len(os.Args) != 3 {
			fail(nil)
		}
		pub, err := release.GenerateKey(os.Args[2])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println(pub)
	case "paketle":
		if err := pack(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "liste":
		if err := list(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	default:
		fail(nil)
	}
}

func pack(args []string) error {
	fs := flag.NewFlagSet("paketle", flag.ContinueOnError)
	key := fs.String("key", "", "")
	version := fs.String("version", "", "")
	mode := fs.String("mode", release.ModeProduction, "")
	in := fs.String("in", "", "")
	out := fs.String("out", "", "")
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { fail(nil) }
	if err := fs.Parse(args); err != nil || *key == "" || *in == "" || *out == "" || fs.NArg() != 0 {
		fail(err)
	}
	priv, err := release.LoadKey(*key)
	if err != nil {
		return err
	}
	src, err := os.Open(*in)
	if err != nil {
		return err
	}
	defer src.Close()
	fi, err := src.Stat()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		return err
	}
	tmp := *out + ".tmp"
	dst, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	h := release.Header{Version: *version, Mode: *mode, Size: fi.Size()}
	if err := release.Write(dst, h, src, priv); err != nil {
		dst.Close()
		return err
	}
	if err := dst.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, *out)
}

// list writes SHA256SUMS and manifest.json beside the files it describes.
func list(args []string) error {
	fs := flag.NewFlagSet("liste", flag.ContinueOnError)
	key := fs.String("key", "", "")
	version := fs.String("version", "", "")
	url := fs.String("url", "", "")
	notes := fs.String("notes", "", "")
	dir := fs.String("dir", "", "")
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { fail(nil) }
	if err := fs.Parse(args); err != nil || *key == "" || *dir == "" || fs.NArg() == 0 {
		fail(err)
	}
	priv, err := release.LoadKey(*key)
	if err != nil {
		return err
	}
	var files []string
	for _, name := range fs.Args() {
		files = append(files, filepath.Join(*dir, name))
	}
	sums, err := release.Checksums(files...)
	if err != nil {
		return err
	}
	m, err := release.MakeManifest(*version, *notes, *url, time.Now(), priv, files...)
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return errors.Join(os.WriteFile(filepath.Join(*dir, "SHA256SUMS"), []byte(sums), 0o644),
		os.WriteFile(filepath.Join(*dir, "manifest.json"), append(b, '\n'), 0o644))
}

func fail(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	fmt.Fprint(os.Stderr, usage)
	os.Exit(2)
}
