package pin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersion(t *testing.T) {
	const badVersion = `"version" must be an exact release`

	tests := []struct {
		name    string
		json    string
		want    string
		wantErr string // substring; "" means no error
	}{
		{name: "release", json: `{ "version": "v0.1.2" }`, want: "v0.1.2"},
		{name: "pre-release", json: `{"version":"v0.1.2-test"}`, want: "v0.1.2-test"},
		{name: "pre-release with dots", json: `{"version":"v0.1.2-rc.1"}`, want: "v0.1.2-rc.1"},
		{name: "unknown settings", json: `{"port": 1, "x": {"version": "y"}, "version": "v10.20.30", "Version": []}`, want: "v10.20.30"},
		{name: "BOM", json: "\uFEFF{\"version\":\"v0.1.2\"}\r\n", want: "v0.1.2"},

		{name: "empty file", json: "", wantErr: "not a valid JSON object"},
		{name: "invalid JSON", json: `{"version": "v0.1.2",}`, wantErr: "not a valid JSON object"},
		{name: "text after the object", json: `{"version":"v0.1.2"} x`, wantErr: "not a valid JSON object"},
		{name: "array", json: `["v0.1.2"]`, wantErr: "not a valid JSON object"},
		{name: "null file", json: `null`, wantErr: `has no "version"`},
		{name: "missing", json: `{}`, wantErr: `has no "version"`},
		{name: "wrong case", json: `{"Version":"v0.1.2"}`, wantErr: `has no "version"`},
		{name: "null", json: `{"version":null}`, wantErr: badVersion},
		{name: "number", json: `{"version":1}`, wantErr: badVersion},
		{name: "empty", json: `{"version":""}`, wantErr: badVersion},
		{name: "latest", json: `{"version":"latest"}`, wantErr: badVersion},
		{name: "dev", json: `{"version":"dev"}`, wantErr: badVersion},
		{name: "no v", json: `{"version":"0.1.2"}`, wantErr: badVersion},
		{name: "partial", json: `{"version":"v0.1"}`, wantErr: badVersion},
		{name: "caret range", json: `{"version":"^v0.1.2"}`, wantErr: badVersion},
		{name: "wildcard", json: `{"version":"v0.1.x"}`, wantErr: badVersion},
		{name: "space", json: `{"version":"v0.1.2 "}`, wantErr: badVersion},
		{name: "newline", json: `{"version":"v0.1.2\n"}`, wantErr: badVersion},
		{name: "uppercase pre-release", json: `{"version":"v0.1.2-RC1"}`, wantErr: badVersion},
		{name: "path", json: `{"version":"v0.1.2-/../../x"}`, wantErr: badVersion},
		{name: "dots", json: `{"version":"v0.1.2-.."}`, wantErr: badVersion},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "kit.json"), []byte(tt.json), 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := Version(dir)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("version = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestVersionNoFile(t *testing.T) {
	if got, err := Version(t.TempDir()); got != "" || err != nil {
		t.Errorf("Version = %q, %v, want no version and no error", got, err)
	}
}

func TestVersionUnreadable(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "kit.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Version(dir); err == nil || !strings.Contains(err.Error(), "reading kit.json") {
		t.Errorf("err = %v, want a reading error", err)
	}
}
