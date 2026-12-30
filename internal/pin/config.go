package pin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

const fileName = "kit.json"

// The version ends up in a path and a URL, so the pattern must not allow
// separators or "..". Pre-releases are lowercase only, because v1.0.0-RC1 and
// v1.0.0-rc1 would share a folder on a case-insensitive file system.
var versionPattern = regexp.MustCompile(`^v\d+\.\d+\.\d+(-[0-9a-z]+([.-][0-9a-z]+)*)?$`)

// Version returns the version in dir's kit.json, or "" if there is no kit.json.
func Version(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", fileName, err)
	}

	// Windows PowerShell and some editors write a BOM, which encoding/json rejects.
	data = bytes.TrimPrefix(data, []byte("\uFEFF"))

	// A map rather than a struct: a struct would also match "Version", and
	// settings this kit doesn't know may have any type.
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(data, &settings); err != nil {
		return "", fmt.Errorf("%s is not a valid JSON object: %w", fileName, err)
	}
	raw, ok := settings["version"]
	if !ok {
		return "", fmt.Errorf(`%s has no "version"`, fileName)
	}
	var version string
	if err := json.Unmarshal(raw, &version); err != nil || !versionPattern.MatchString(version) {
		return "", fmt.Errorf(`%s: "version" must be an exact release like "v1.2.3", not %s`, fileName, raw)
	}
	return version, nil
}
