// Package pin runs the version of kit that a folder's kit.json asks for.
//
// Every later release is started by launchers already installed, so three
// things must keep working: "version" in kit.json, the arguments being passed
// on unchanged, and the launchedEnv variable.
package pin

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"

	"github.com/learnpoint/kit/internal/upgrade"
)

// launchedEnv is set to the wanted version when kit starts another version.
// A kit that sees it never starts another one, so kit can't loop.
const launchedEnv = "KIT_LAUNCHED_VERSION"

// Run runs kit with args as the version in the current folder's kit.json.
// If done is false, the running kit is the one to use and nothing was run.
func Run(running string, args []string, stdout, stderr io.Writer) (code int, done bool) {
	if want := os.Getenv(launchedEnv); want != "" {
		if want != running {
			fmt.Fprintf(stderr, "kit: started as version %s, but this is %s\n", want, running)
			return 1, true
		}
		return 0, false
	}

	if running == "dev" {
		if isFile(fileName) {
			fmt.Fprintf(stdout, "Ignoring %s: this is a development build\n", fileName)
		}
		return 0, false
	}

	version, err := Version(".")
	if err != nil {
		fmt.Fprintf(stderr, "kit: %v\n", err)
		return 1, true
	}
	if version == "" {
		return 0, false
	}
	fmt.Fprintf(stdout, "Using kit %s (from %s)\n", version, fileName)
	if version == running {
		return 0, false
	}

	userCache, err := os.UserCacheDir()
	if err != nil {
		fmt.Fprintf(stderr, "kit: finding the cache folder: %v\n", err)
		return 1, true
	}
	exe, err := cache{
		dir:         filepath.Join(userCache, "kit"),
		downloadURL: upgrade.DownloadURL,
		goos:        runtime.GOOS,
		goarch:      runtime.GOARCH,
		userAgent:   "kit/" + running,
		client:      &http.Client{Timeout: upgrade.HTTPTimeout},
	}.executable(version, stdout)
	if err != nil {
		fmt.Fprintf(stderr, "kit: can't get the version in %s: %v\n", fileName, err)
		return 1, true
	}

	code, err = launch(exe, args, append(os.Environ(), launchedEnv+"="+version))
	if err != nil {
		fmt.Fprintf(stderr, "kit: can't start kit %s: %v\nDelete %s and try again.\n", version, err, exe)
		return 1, true
	}
	return code, true
}
