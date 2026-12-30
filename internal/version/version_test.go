package version

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string // exact match
		wantStderr string // substring; "" means stderr must be empty
	}{
		{name: "prints version", args: nil, wantCode: 0, wantStdout: "1.2.3\n"},
		{name: "-h prints help", args: []string{"-h"}, wantCode: 0, wantStdout: "Usage: kit version\n\nPrint the version of the installed kit. In a folder with a kit.json,\nprint the version it asks for too.\n\nAlso available as: kit -v, kit --version\n"},
		{name: "extra argument", args: []string{"extra"}, wantCode: 2, wantStderr: "unexpected arguments"},
		{name: "unknown flag", args: []string{"-x"}, wantCode: 2, wantStderr: "flag provided but not defined: -x"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Command("1.2.3").Run(tt.args, &stdout, &stderr)

			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d", code, tt.wantCode)
			}
			if stdout.String() != tt.wantStdout {
				t.Errorf("stdout = %q, want %q", stdout.String(), tt.wantStdout)
			}
			if tt.wantStderr == "" && stderr.Len() > 0 {
				t.Errorf("stderr = %q, want empty", stderr.String())
			}
			if !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), tt.wantStderr)
			}
		})
	}
}

func TestRunKitJSON(t *testing.T) {
	tests := []struct {
		name       string
		version    string
		json       string
		wantCode   int
		wantStdout string // exact match
		wantStderr string // substring; "" means stderr must be empty
	}{
		{name: "pinned", version: "v0.1.3", json: `{"version":"v0.1.2"}`, wantStdout: "v0.1.3 (installed)\nv0.1.2 (from kit.json)\n"},
		{name: "development build", version: "dev", json: `{"version":"v0.1.2"}`, wantStdout: "dev (installed)\nv0.1.2 (from kit.json, ignored by a development build)\n"},
		{name: "invalid", version: "v0.1.3", json: `{}`, wantCode: 1, wantStdout: "v0.1.3 (installed)\n", wantStderr: `kit version: kit.json has no "version"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if err := os.WriteFile("kit.json", []byte(tt.json), 0o644); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			if code := Command(tt.version).Run(nil, &stdout, &stderr); code != tt.wantCode {
				t.Errorf("exit code = %d, want %d", code, tt.wantCode)
			}
			if stdout.String() != tt.wantStdout {
				t.Errorf("stdout = %q, want %q", stdout.String(), tt.wantStdout)
			}
			if tt.wantStderr == "" && stderr.Len() > 0 || !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr = %q, want %q", stderr.String(), tt.wantStderr)
			}
		})
	}
}
