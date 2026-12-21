package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPostgresDSNPrecedence(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	os.WriteFile(cfgPath, []byte(`{"database":{"host":"10.1.2.3","port":6000,"user":"u","password":"p","dbname":"d","sslmode":"require"}}`), 0o644)
	t.Setenv("ARTEX_CONFIG", cfgPath)

	// no env DSN → built from config file fields
	t.Setenv("ARTEX_PG_DSN", "")
	got, _, err := PostgresDSN()
	want := "postgres://u:p@10.1.2.3:6000/d?sslmode=require"
	if err != nil || got != want {
		t.Fatalf("from file: got %q err %v want %q", got, err, want)
	}

	// env wins over config file
	t.Setenv("ARTEX_PG_DSN", "postgres://envwins/x")
	if got, _, err := PostgresDSN(); err != nil || got != "postgres://envwins/x" {
		t.Fatalf("env should win, got %q err %v", got, err)
	}

	// no env, no file → error (no built-in default)
	t.Setenv("ARTEX_PG_DSN", "")
	t.Setenv("ARTEX_CONFIG", filepath.Join(dir, "nope.json"))
	if got, _, err := PostgresDSN(); err == nil {
		t.Fatalf("missing config should error, got %q", got)
	}

	// full dsn in config file is used verbatim
	os.WriteFile(cfgPath, []byte(`{"database":{"dsn":"postgres://full/dsn"}}`), 0o644)
	t.Setenv("ARTEX_CONFIG", cfgPath)
	if got, _, err := PostgresDSN(); err != nil || got != "postgres://full/dsn" {
		t.Fatalf("file dsn verbatim, got %q err %v", got, err)
	}
}

func TestRedact(t *testing.T) {
	cases := []struct {
		name string
		in   string
		leak string
		want string
	}{
		{
			name: "url userinfo password",
			in:   "postgres://artex:s3cr3t@127.0.0.1:5432/artex?sslmode=disable",
			leak: "s3cr3t",
			want: "postgres://artex:%2A%2A%2A%2A@127.0.0.1:5432/artex?sslmode=disable",
		},
		{
			name: "url query password",
			in:   "postgres://artex@127.0.0.1:5432/artex?password=s3cr3t&sslmode=disable",
			leak: "s3cr3t",
			want: "postgres://artex@127.0.0.1:5432/artex?password=%2A%2A%2A%2A&sslmode=disable",
		},
		{
			name: "libpq kv dsn",
			in:   "host=127.0.0.1 user=artex password=s3cr3t dbname=artex",
			leak: "s3cr3t",
			want: "host=127.0.0.1 user=artex password=**** dbname=artex",
		},
		{
			name: "malformed url with password",
			in:   "postgres://artex:s3cr3t@bad host:5432/artex",
			leak: "s3cr3t",
			want: "postgres://artex:****@bad host:5432/artex",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Redact(tc.in)
			if got != tc.want {
				t.Fatalf("Redact(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
