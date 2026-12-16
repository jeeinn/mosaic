package orm

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
)

func TestConfigureIntegrityReadConnection(t *testing.T) {
	cfg := &config.Config{}
	cfg.Database.Connection.URL = "sqlite:storage/mosaic.sqlite"
	cfg.Database.MaxConnections = 1

	cfg.App.Env = config.Testing
	ConfigureIntegrityReadConnection(cfg, nil)
	if _, ok := cfg.Database.Connections[IntegrityReadConnection]; ok {
		t.Fatal("testing environment must fall back to the shared connection")
	}

	cfg.App.Env = config.Local
	ConfigureIntegrityReadConnection(cfg, nil)
	conn, ok := cfg.Database.Connections[IntegrityReadConnection]
	if !ok {
		t.Fatal("local environment should register the read-only connection")
	}
	if !strings.Contains(conn.URL, "_query_only=1") {
		t.Fatalf("registered URL = %q, want _query_only=1", conn.URL)
	}
}

func TestBuildIntegrityReadConnectionSQLite(t *testing.T) {
	conn, ok := BuildIntegrityReadConnection("sqlite:storage/mosaic.sqlite", 4)
	if !ok {
		t.Fatal("expected a read-only SQLite connection")
	}
	if !strings.Contains(conn.URL, "_query_only=1") {
		t.Fatalf("URL = %q, want _query_only=1", conn.URL)
	}
	if len(conn.Init) != 1 || conn.Init[0] != "PRAGMA query_only = ON" {
		t.Fatalf("Init = %#v, want PRAGMA query_only = ON", conn.Init)
	}
	if conn.MaxConnections != 1 {
		t.Fatalf("MaxConnections = %d, want 1", conn.MaxConnections)
	}
	// Preserve existing query parameters while forcing the read-only pragma.
	conn, ok = BuildIntegrityReadConnection("sqlite:storage/mosaic.sqlite?cache=private", 4)
	if !ok {
		t.Fatal("expected a read-only SQLite connection with existing params")
	}
	if !strings.Contains(conn.URL, "_query_only=1") || !strings.Contains(conn.URL, "cache=private") {
		t.Fatalf("URL = %q, want _query_only=1 and preserved cache=private", conn.URL)
	}
	for _, raw := range []string{"", "sqlite::memory:", "sqlite:file::memory:?cache=shared", "sqlite:storage/mosaic.sqlite?mode=memory"} {
		if _, ok := BuildIntegrityReadConnection(raw, 4); ok {
			t.Fatalf("BuildIntegrityReadConnection(%q) should be disabled", raw)
		}
	}
}

func TestBuildIntegrityReadConnectionPostgres(t *testing.T) {
	raw := "postgres://mosaic:secret@127.0.0.1:5432/mosaic_test?sslmode=disable"
	conn, ok := BuildIntegrityReadConnection(raw, 4)
	if !ok {
		t.Fatal("expected a read-only PostgreSQL connection")
	}
	if conn.URL != raw {
		t.Fatalf("URL = %q, want %q", conn.URL, raw)
	}
	if conn.MaxConnections != 4 {
		t.Fatalf("MaxConnections = %d, want 4", conn.MaxConnections)
	}
	if len(conn.Init) != 1 || conn.Init[0] != "SET default_transaction_read_only = on" {
		t.Fatalf("Init = %#v, want default_transaction_read_only=on", conn.Init)
	}
}

func TestIntegrityReadSQLiteRejectsWrites(t *testing.T) {
	dbPath := filepath.ToSlash(filepath.Join(t.TempDir(), "integrity-read.sqlite"))

	writable, err := db.Open(db.Config{URL: "sqlite:" + dbPath, MaxConnections: 1}, sqlite.Driver)
	if err != nil {
		t.Fatalf("open writable sqlite: %v", err)
	}
	wctx := writable.Context(context.Background())
	if _, err := db.Exec(wctx, `CREATE TABLE t (id TEXT PRIMARY KEY)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if _, err := db.Exec(wctx, `INSERT INTO t (id) VALUES (?)`, "row-1"); err != nil {
		t.Fatalf("insert: %v", err)
	}
	_ = writable.Close()

	conn, ok := BuildIntegrityReadConnection("sqlite:"+dbPath, 2)
	if !ok {
		t.Fatal("expected read-only config")
	}
	readOnly, err := db.Open(db.Config{
		URL:            conn.URL,
		MaxConnections: conn.MaxConnections,
		Init:           conn.Init,
	}, sqlite.Driver)
	if err != nil {
		t.Fatalf("open read-only sqlite: %v", err)
	}
	defer readOnly.Close()
	rctx := readOnly.Context(context.Background())

	rows, err := db.Select[string](rctx, `SELECT id FROM t`)
	if err != nil {
		t.Fatalf("select on read-only connection: %v", err)
	}
	if len(rows) != 1 || rows[0] != "row-1" {
		t.Fatalf("rows = %#v, want [row-1]", rows)
	}
	if _, err := db.Exec(rctx, `INSERT INTO t (id) VALUES (?)`, "row-2"); err == nil {
		t.Fatal("insert on mode=ro connection unexpectedly succeeded")
	}
}
