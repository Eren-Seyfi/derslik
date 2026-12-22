// Command release makes the release key and signs update files. It runs on the
// developer's computer only; the key it makes never goes into the repository.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"derslik/internal/release"
)

const usage = `Kullanım:
  release anahtar <yol>
      Yayın anahtarını oluşturur, açık anahtarı yazar. Var olan anahtarın üzerine yazmaz.
  release paketle -key <yol> -version <x.y.z> -mode <production|development> -in <kurulum.exe> -out <dosya>
      Kurulum dosyasını imzalı güncelleme dosyası yapar.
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

func fail(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	fmt.Fprint(os.Stderr, usage)
	os.Exit(2)
}
