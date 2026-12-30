package pin

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/learnpoint/kit/internal/upgrade"
)

// cache holds everything getting a version depends on, so tests can point it
// at a local server and a temporary folder.
type cache struct {
	dir         string
	downloadURL string
	goos        string
	goarch      string
	userAgent   string
	client      *http.Client
}

// executable returns the path of the given version's executable. It is
// downloaded first if it isn't in the cache.
func (c cache) executable(version string, stdout io.Writer) (string, error) {
	// The platform is in the name because a home folder can be shared
	// between machines, and one Mac can run both amd64 and arm64.
	name := "kit_" + c.goos + "_" + c.goarch
	if c.goos == "windows" {
		name += ".exe"
	}
	exe := filepath.Join(c.dir, version, name)
	if isFile(exe) {
		return exe, nil
	}

	fmt.Fprintf(stdout, "Downloading kit %s\n", version)
	bin, err := upgrade.Release{
		Tag:         version,
		DownloadURL: c.downloadURL,
		GOOS:        c.goos,
		GOARCH:      c.goarch,
		UserAgent:   c.userAgent,
		Client:      c.client,
	}.Binary()
	if err != nil {
		return "", err
	}
	if err := install(exe, bin); err != nil {
		return "", fmt.Errorf("saving kit %s: %w", version, err)
	}
	return exe, nil
}

// install writes data to exe. The file is renamed into place when it is
// complete, so other kit processes never see a half-written one.
func install(exe string, data []byte) error {
	dir := filepath.Dir(exe)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kit-download-*")
	if err != nil {
		return err
	}
	// Fails harmlessly once the temp file has been renamed into place.
	defer os.Remove(tmp.Name())

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	// Without this, a power failure could leave a complete name with
	// incomplete content, and a cached file isn't verified again.
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		return err
	}
	if err := moveFile(tmp.Name(), exe); err != nil {
		// If exe exists, another kit downloaded the same version at the
		// same time and finished first. That file is complete, so use it.
		if isFile(exe) {
			return nil
		}
		return err
	}
	return nil
}

func isFile(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.Mode().IsRegular()
}
