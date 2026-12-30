package pin

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

const asset = "kit_linux_amd64.tar.gz"

func makeArchive(t *testing.T, body string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "kit", Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func checksums(archive []byte) []byte {
	sum := sha256.Sum256(archive)
	return []byte(hex.EncodeToString(sum[:]) + "  " + asset + "\n")
}

// releaseFiles is what a fake GitHub serves, by URL path.
func releaseFiles(t *testing.T) map[string][]byte {
	archive := makeArchive(t, "kit binary")
	return map[string][]byte{
		"/v0.1.2/" + asset:      archive,
		"/v0.1.2/checksums.txt": checksums(archive),
	}
}

func testCache(t *testing.T, h http.Handler) cache {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return cache{
		dir:         filepath.Join(t.TempDir(), "kit"),
		downloadURL: srv.URL,
		goos:        "linux",
		goarch:      "amd64",
		userAgent:   "kit/test",
		client:      srv.Client(),
	}
}

func serveFiles(files map[string][]byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(data)
	}
}

// cachedFiles returns the names of all files under dir.
func cachedFiles(t *testing.T, dir string) []string {
	t.Helper()
	var names []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			names = append(names, d.Name())
		}
		return err
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return names
}

func TestExecutable(t *testing.T) {
	var requests atomic.Int32
	files := serveFiles(releaseFiles(t))
	c := testCache(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		files(w, r)
	}))

	var stdout bytes.Buffer
	exe, err := c.executable("v0.1.2", &stdout)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(c.dir, "v0.1.2", "kit_linux_amd64"); exe != want {
		t.Errorf("exe = %q, want %q", exe, want)
	}
	if got, err := os.ReadFile(exe); err != nil || string(got) != "kit binary" {
		t.Errorf("content = %q, %v", got, err)
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(exe); err != nil || info.Mode().Perm() != 0o755 {
			t.Errorf("stat = %v, %v, want mode 0755", info, err)
		}
	}
	if got, want := stdout.String(), "Downloading kit v0.1.2\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}

	requests.Store(0)
	stdout.Reset()
	again, err := c.executable("v0.1.2", &stdout)
	if err != nil || again != exe {
		t.Errorf("cached: exe = %q, %v, want %q", again, err, exe)
	}
	if n := requests.Load(); n != 0 || stdout.Len() > 0 {
		t.Errorf("cached: %d requests, stdout %q, want none", n, stdout.String())
	}
	if files := cachedFiles(t, c.dir); len(files) != 1 {
		t.Errorf("files in the cache = %v, want only the executable", files)
	}
}

func TestExecutableErrors(t *testing.T) {
	tests := []struct {
		name    string
		version string
		goarch  string
		change  func(files map[string][]byte)
		wantErr string
	}{
		{name: "unknown version", version: "v9.9.9", goarch: "amd64", wantErr: "release v9.9.9 not found"},
		{name: "no build for platform", version: "v0.1.2", goarch: "riscv64", wantErr: "no release build for linux/riscv64 in v0.1.2"},
		{
			name: "wrong checksum", version: "v0.1.2", goarch: "amd64",
			change:  func(files map[string][]byte) { files["/v0.1.2/checksums.txt"] = checksums([]byte("other")) },
			wantErr: "checksum mismatch",
		},
		{
			name: "broken archive", version: "v0.1.2", goarch: "amd64",
			change: func(files map[string][]byte) {
				files["/v0.1.2/"+asset] = []byte("not gzip")
				files["/v0.1.2/checksums.txt"] = checksums([]byte("not gzip"))
			},
			wantErr: "extracting " + asset,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := releaseFiles(t)
			if tt.change != nil {
				tt.change(files)
			}
			c := testCache(t, serveFiles(files))
			c.goarch = tt.goarch

			_, err := c.executable(tt.version, io.Discard)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("err = %v, want it to contain %q", err, tt.wantErr)
			}
			if files := cachedFiles(t, c.dir); len(files) > 0 {
				t.Errorf("files in the cache = %v, want none", files)
			}
		})
	}
}

func TestExecutableServerDown(t *testing.T) {
	srv := httptest.NewServer(nil)
	srv.Close()
	c := cache{dir: t.TempDir(), downloadURL: srv.URL, goos: "linux", goarch: "amd64", client: &http.Client{}}

	if _, err := c.executable("v0.1.2", io.Discard); err == nil || !strings.Contains(err.Error(), "downloading "+srv.URL) {
		t.Errorf("err = %v, want a download error", err)
	}
	if files := cachedFiles(t, c.dir); len(files) > 0 {
		t.Errorf("files in the cache = %v, want none", files)
	}
}

func TestExecutableAtTheSameTime(t *testing.T) {
	const n = 4
	// No archive is sent until all have asked for one, so nobody finds the
	// executable of another in the cache.
	var waiting sync.WaitGroup
	waiting.Add(n)
	files := serveFiles(releaseFiles(t))
	c := testCache(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, asset) {
			waiting.Done()
			waiting.Wait()
		}
		files(w, r)
	}))

	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			exe, err := c.executable("v0.1.2", io.Discard)
			if err != nil {
				t.Error(err)
				return
			}
			if got, err := os.ReadFile(exe); err != nil || string(got) != "kit binary" {
				t.Errorf("content = %q, %v", got, err)
			}
		})
	}
	wg.Wait()
	if files := cachedFiles(t, c.dir); len(files) != 1 {
		t.Errorf("files in the cache = %v, want only the executable", files)
	}
}
