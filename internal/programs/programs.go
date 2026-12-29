// Package programs has what runs on nodes: the pinned Xray, which is downloaded once, and the gate, which
// build.sh puts inside of the panel.
package programs

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/only-ports/hopium/internal/problem"
)

// Version of the panel, set by build.sh.
var Version = "dev"

// XrayVersion belongs to this version of the panel.
const XrayVersion = "26.3.27"

// By the name of the processor as uname gives it.
var xrayFiles = map[string]struct{ name, sha256 string }{
	"x86_64":  {"Xray-linux-64.zip", "23cd9af937744d97776ee35ecad4972cf4b2109d1e0fe6be9930467608f7c8ae"},
	"aarch64": {"Xray-linux-arm64-v8a.zip", "4d30283ae614e3057f730f67cd088a42be6fdf91f8639d82cb69e48cde80413c"},
}

//go:embed all:dist
var dist embed.FS

// Gate returns the program of the gate for a processor.
func Gate(arch string) ([]byte, error) {
	data, err := dist.ReadFile("dist/" + arch)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, problem.New("gate-not-built", "arch", arch)
	}
	return data, err
}

var (
	mu       sync.Mutex
	unpacked = map[string][]byte{}
)

// Xray returns the program Xray for a processor. The archive is kept in the folder cache.
func Xray(ctx context.Context, cache, arch string) ([]byte, error) {
	return part(ctx, cache, arch, "xray")
}

// Data returns a list of sites or addresses that comes with Xray: geosite.dat or geoip.dat. It is the same for all
// processors, so without one the archive that is here already is good enough.
func Data(ctx context.Context, cache, arch, name string) ([]byte, error) {
	if arch == "" {
		arch = "x86_64"
		for other, file := range xrayFiles {
			if _, err := os.Stat(filepath.Join(cache, "xray-"+XrayVersion+"-"+file.name)); err == nil {
				arch = other
			}
		}
	}
	return part(ctx, cache, arch, name)
}

// part takes a file out of the archive.
func part(ctx context.Context, cache, arch, name string) ([]byte, error) {
	mu.Lock()
	defer mu.Unlock()
	key := arch + "/" + name
	if data := unpacked[key]; data != nil {
		return data, nil
	}
	data, err := archive(ctx, cache, arch)
	if err != nil {
		return nil, err
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	f, err := z.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if data, err = io.ReadAll(f); err == nil {
		unpacked[key] = data
	}
	return data, err
}

func archive(ctx context.Context, cache, arch string) ([]byte, error) {
	want, ok := xrayFiles[arch]
	if !ok {
		return nil, problem.New("arch-unknown", "arch", arch)
	}
	path := filepath.Join(cache, "xray-"+XrayVersion+"-"+want.name)
	url := "https://github.com/XTLS/Xray-core/releases/download/v" + XrayVersion + "/" + want.name
	data, err := os.ReadFile(path)
	if err == nil && sum(data) == want.sha256 {
		return data, nil
	}
	if data, err = get(ctx, url); err != nil {
		return nil, problem.New("xray-download", "url", url, "path", path, "detail", err)
	}
	if sum(data) != want.sha256 {
		return nil, problem.New("xray-download", "url", url, "path", path, "detail", "the checksum is wrong")
	}
	return data, errors.Join(os.MkdirAll(cache, 0o755), os.WriteFile(path, data, 0o644))
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func get(ctx context.Context, url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the answer is %s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 200<<20))
}
