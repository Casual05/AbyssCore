// Build the embedded frontend and the Linux binary before packaging.
// The packager runs on the host, including Windows, and writes Unix file modes.
package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"debug/elf"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const out = "release/linux-x64"

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func read(path string) []byte {
	b, err := os.ReadFile(path)
	check(err)
	return b
}

func main() {
	var metadata struct{ Version string }
	check(json.Unmarshal(read("package.json"), &metadata))
	if !regexp.MustCompile("^[0-9]+[.][0-9]+[.][0-9]+$").MatchString(metadata.Version) {
		log.Fatal("Invalid version in package.json")
	}
	check(os.MkdirAll(out, 0755))
	const exe = out + "/AbyssCore"
	f, err := elf.Open(exe)
	check(err)
	if f.Machine != elf.EM_X86_64 || f.Class != elf.ELFCLASS64 || f.Section(".interp") != nil {
		log.Fatal("Expected a standalone x86-64 ELF")
	}
	check(f.Close())

	name := "AbyssCore-" + metadata.Version + "-linux-x64.tar.gz"
	file, err := os.Create(filepath.Join(out, name))
	check(err)
	gz := gzip.NewWriter(file)
	w := tar.NewWriter(gz)
	var sums strings.Builder
	add := func(n string, mode int64, data []byte) {
		check(w.WriteHeader(&tar.Header{Name: n, Mode: mode, Size: int64(len(data)), Typeflag: tar.TypeReg}))
		_, err = w.Write(data)
		check(err)
	}
	// Deliberate allowlist. Do not include server data, private keys or test assets.
	files := []struct {
		path, name string
		mode       int64
	}{
		{exe, "AbyssCore", 0755},
		{"Linux改写/abyss-core.service", "abyss-core.service", 0644},
		{"Linux改写/check-linux.sh", "check-linux.sh", 0755},
		{"Linux改写/Linux部署说明.md", "README.md", 0644},
		{"Linux改写/Linux面板使用说明.md", "GUIDE.md", 0644},
		{"Linux改写/面板预览.png", "images/dashboard.png", 0644},
		{"Linux改写/Linux路径设置.png", "images/paths.png", 0644},
		{"Linux改写/手机路径设置.png", "images/mobile.png", 0644},
		{"Linux改写/实时控制台.png", "images/console.png", 0644},
		{"LICENSE", "LICENSE", 0644},
	}
	// The project docs share a directory. Use the same allowlist to translate
	// their relative links to the ASCII names used in the release archive.
	var refs []string
	for _, item := range files {
		switch filepath.Ext(item.path) {
		case ".md", ".png":
			refs = append(refs, "]("+filepath.Base(item.path)+")", "]("+item.name+")")
		}
	}
	links := strings.NewReplacer(refs...)
	for _, item := range files {
		b := read(item.path)
		if strings.HasSuffix(item.name, ".md") {
			b = []byte(links.Replace(string(b)))
		}
		switch item.name {
		case "README.md", "GUIDE.md", "check-linux.sh", "abyss-core.service", "LICENSE":
			b = []byte(strings.ReplaceAll(string(b), "\r\n", "\n"))
		}
		add(item.name, item.mode, b)
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(b), item.name)
	}
	add("SHA256SUMS", 0644, []byte(sums.String()))
	check(w.Close())
	check(gz.Close())
	check(file.Close())
	sum := fmt.Sprintf("%x  %s\n", sha256.Sum256(read(filepath.Join(out, name))), name)
	check(os.WriteFile(filepath.Join(out, name+".sha256"), []byte(sum), 0644))
	fmt.Println(out)
	fmt.Print(sum)
}
