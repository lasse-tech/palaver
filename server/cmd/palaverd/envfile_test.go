// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadEnvFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "palaverd.env")
	content := `# comment
; comment

PALAVER_T_PLAIN=postgres:///palaver?host=/var/run/postgresql
PALAVER_T_DOUBLE="a \"b\" c"
PALAVER_T_SINGLE='x y'
  PALAVER_T_SPACES = v
PALAVER_T_EMPTY=
PALAVER_T_SET=from-file
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"PALAVER_T_PLAIN", "PALAVER_T_DOUBLE", "PALAVER_T_SINGLE", "PALAVER_T_SPACES", "PALAVER_T_EMPTY"} {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PALAVER_T_SET", "from-env")
	if err := loadEnvFile(path); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"PALAVER_T_PLAIN":  "postgres:///palaver?host=/var/run/postgresql",
		"PALAVER_T_DOUBLE": `a "b" c`,
		"PALAVER_T_SINGLE": "x y",
		"PALAVER_T_SPACES": "v",
		"PALAVER_T_EMPTY":  "",
		"PALAVER_T_SET":    "from-env",
	}
	for k, v := range want {
		got, ok := os.LookupEnv(k)
		if !ok || got != v {
			t.Errorf("%s = %q (set %v), want %q", k, got, ok, v)
		}
	}
}

func TestLoadEnvFileErrors(t *testing.T) {
	for _, content := range []string{"NOEQUALS\n", "1BAD=x\n", "K=\"open\n"} {
		path := filepath.Join(t.TempDir(), "bad.env")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := loadEnvFile(path); err == nil {
			t.Errorf("%q: no error", content)
		}
	}
	if err := loadEnvFile(filepath.Join(t.TempDir(), "missing.env")); err == nil {
		t.Error("missing file: no error")
	}
}
