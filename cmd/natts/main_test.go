package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAPIToken(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	good, empty := write("good", "from-file\n"), write("empty", "\n")

	for _, tc := range []struct {
		name, token, file, want string
	}{
		{"variable", "from-env", "", "from-env"},
		{"file without its newline", "", good, "from-file"},
		{"both", "from-env", good, ""},
		{"neither", "", "", ""},
		{"empty file", "", empty, ""},
		{"missing file", "", filepath.Join(dir, "none"), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CF_API_TOKEN", tc.token)
			t.Setenv("CF_API_TOKEN_FILE", tc.file)
			got, err := apiToken()
			if got != tc.want || (err != nil) != (tc.want == "") {
				t.Errorf("got %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}
