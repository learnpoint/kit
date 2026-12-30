package main

import (
	"bufio"
	"bytes"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// These tests run real binaries, because launching another version replaces
// the process (or waits for a child process on windows). The launched
// version is placed in the cache beforehand, so nothing is downloaded.

const (
	installedVersion = "v1.0.0"
	pinnedVersion    = "v1.0.1"
)

func buildKit(t *testing.T, version string) string {
	t.Helper()
	if testing.Short() {
		t.Skip("builds a binary")
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go not found on PATH")
	}
	bin := filepath.Join(t.TempDir(), "kit.exe") // the extension is harmless outside windows
	build := exec.Command(goBin, "build", "-ldflags", "-X main.version="+version, "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// useTempCache points the user's cache folder at a temporary folder and
// returns the path where kit looks for the pinned version.
func useTempCache(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("LocalAppData", dir)   // windows
	t.Setenv("HOME", dir)           // macos
	t.Setenv("XDG_CACHE_HOME", dir) // linux
	userCache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	name := "kit_" + runtime.GOOS + "_" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	exe := filepath.Join(userCache, "kit", pinnedVersion, name)
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	return exe
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, data, 0o755); err != nil {
		t.Fatal(err)
	}
}

// newSite returns a folder with a kit.json for version and a src folder.
func newSite(t *testing.T, version string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "kit.json"), []byte(`{"version": "`+version+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "index.html"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func runKit(t *testing.T, bin, dir string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); cmd.ProcessState == nil {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), out.String(), errOut.String()
}

func TestPinnedVersion(t *testing.T) {
	installed := buildKit(t, installedVersion)
	pinned := buildKit(t, pinnedVersion)
	copyFile(t, pinned, useTempCache(t))
	const using = "Using kit " + pinnedVersion + " (from kit.json)\n"

	t.Run("build", func(t *testing.T) {
		dir := newSite(t, pinnedVersion)
		code, stdout, stderr := runKit(t, installed, dir, "build")
		if code != 0 || !strings.HasPrefix(stdout, using+"built docs/ in ") || stderr != "" {
			t.Errorf("code %d, stdout %q, stderr %q", code, stdout, stderr)
		}
		if _, err := os.Stat(filepath.Join(dir, "docs", "index.html")); err != nil {
			t.Error(err)
		}
	})

	t.Run("exit code 1", func(t *testing.T) {
		dir := newSite(t, pinnedVersion)
		if err := os.WriteFile(filepath.Join(dir, "src", "a.html"), []byte("<!-- missing.html -->"), 0o644); err != nil {
			t.Fatal(err)
		}
		code, _, stderr := runKit(t, installed, dir, "build")
		if code != 1 || !strings.Contains(stderr, "kit build: 1 error, nothing written") {
			t.Errorf("code %d, stderr %q", code, stderr)
		}
	})

	t.Run("arguments and exit code 2", func(t *testing.T) {
		code, _, stderr := runKit(t, installed, newSite(t, pinnedVersion), `a "b" c\`, "")
		if code != 2 || !strings.Contains(stderr, `unknown command "a \"b\" c\\"`) {
			t.Errorf("code %d, stderr %q", code, stderr)
		}
	})

	t.Run("same version", func(t *testing.T) {
		code, stdout, stderr := runKit(t, pinned, newSite(t, pinnedVersion), "build")
		if code != 0 || !strings.HasPrefix(stdout, using+"built docs/ in ") || stderr != "" {
			t.Errorf("code %d, stdout %q, stderr %q", code, stdout, stderr)
		}
	})

	t.Run("version", func(t *testing.T) {
		code, stdout, stderr := runKit(t, installed, newSite(t, "v9.9.9"), "version")
		if want := "v1.0.0 (installed)\nv9.9.9 (from kit.json)\n"; code != 0 || stdout != want || stderr != "" {
			t.Errorf("code %d, stdout %q, stderr %q, want stdout %q", code, stdout, stderr, want)
		}
	})

	t.Run("invalid kit.json", func(t *testing.T) {
		code, stdout, stderr := runKit(t, installed, newSite(t, "latest"), "build")
		if code != 1 || stdout != "" || !strings.Contains(stderr, `kit: kit.json: "version" must be`) {
			t.Errorf("code %d, stdout %q, stderr %q", code, stdout, stderr)
		}
	})

	t.Run("dev and interrupt", func(t *testing.T) { testInterrupt(t, installed) })
}

// testInterrupt starts kit dev as the pinned version, checks that the pinned
// version answers, and stops it like Ctrl+C does.
func testInterrupt(t *testing.T, bin string) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	cmd := exec.Command(bin, "dev", "--port", fmt.Sprint(port))
	cmd.Dir = newSite(t, pinnedVersion)
	cmd.SysProcAttr = interruptible()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// Also ends the read loops below if kit hangs.
	timeout := time.AfterFunc(20*time.Second, func() { cmd.Process.Kill() })
	defer timeout.Stop()

	var output strings.Builder
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		fmt.Fprintln(&output, sc.Text())
		if strings.HasPrefix(sc.Text(), "Press Ctrl+C") {
			break
		}
	}
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/", port))
	if err != nil {
		cmd.Process.Kill()
		t.Fatalf("%v\nstdout: %s", err, output.String())
	}
	resp.Body.Close()
	if got, want := resp.Header.Get("Server"), "kit/"+pinnedVersion; got != want {
		t.Errorf("Server = %q, want %q", got, want)
	}

	if err := interrupt(cmd.Process); err != nil {
		cmd.Process.Kill()
		t.Fatal(err)
	}
	for sc.Scan() {
		fmt.Fprintln(&output, sc.Text())
	}
	if err := sc.Err(); err != nil {
		t.Errorf("reading stdout: %v", err)
	}
	if err := cmd.Wait(); err != nil {
		t.Errorf("kit dev: %v, want exit code 0", err)
	}
	if !strings.Contains(output.String(), "Shutting down...") {
		t.Errorf("stdout = %q, want a normal shutdown", output.String())
	}
}

// The file cached as the pinned version is the installed version, so it would
// start itself forever without the loop guard. The guard's error also shows
// which commands start the pinned version.
func TestPinnedVersionLoop(t *testing.T) {
	installed := buildKit(t, installedVersion)
	copyFile(t, installed, useTempCache(t))
	dir := newSite(t, pinnedVersion)

	tests := []struct {
		args     string
		launches bool
	}{
		{"", true},
		{"help", true},
		{"--help", true},
		{"build", true},
		{"build --help", true},
		{"dev", true},
		{"serve", true},
		{"copy", true},
		{"unknown", true},
		{"version", false},
		{"-v", false},
		{"--version", false},
		{"upgrade --help", false},
		{"update --help", false},
	}
	for _, tt := range tests {
		t.Run("kit "+tt.args, func(t *testing.T) {
			code, _, stderr := runKit(t, installed, dir, strings.Fields(tt.args)...)
			if !tt.launches {
				if code != 0 || stderr != "" {
					t.Errorf("code %d, stderr %q, want the installed kit to run", code, stderr)
				}
				return
			}
			if want := "kit: started as version v1.0.1, but this is v1.0.0\n"; code != 1 || stderr != want {
				t.Errorf("code %d, stderr %q, want %q", code, stderr, want)
			}
		})
	}
}

func TestPinnedVersionBrokenCache(t *testing.T) {
	installed := buildKit(t, installedVersion)
	exe := useTempCache(t)
	if err := os.WriteFile(exe, []byte("not a program"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := runKit(t, installed, newSite(t, pinnedVersion), "build")
	if code != 1 || !strings.Contains(stderr, "can't start kit v1.0.1") || !strings.Contains(stderr, "Delete "+exe) {
		t.Errorf("code %d, stderr %q", code, stderr)
	}
}

func TestDevelopmentBuildIgnoresKitJSON(t *testing.T) {
	t.Chdir(newSite(t, "invalid"))
	var stdout, stderr bytes.Buffer
	code := run([]string{"build"}, &stdout, &stderr)
	if code != 0 || !strings.HasPrefix(stdout.String(), "Ignoring kit.json: this is a development build\nbuilt docs/") || stderr.Len() > 0 {
		t.Errorf("code %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
}
