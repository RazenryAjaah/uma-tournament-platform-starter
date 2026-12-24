package migrate

import (
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestLoadMigrationsSortsAndNormalizesLineEndings(t *testing.T) {
	fsys := fstest.MapFS{
		"000002_second.up.sql": {Data: []byte("SELECT 2;\n")},
		"000001_first.up.sql":  {Data: []byte("SELECT 1;\r\n")},
		"README.md":            {Data: []byte("ignore non-migration")},
	}

	list, err := LoadMigrations(fsys)
	if err != nil {
		t.Fatalf("expected valid migrations, got %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 migrations, got %d", len(list))
	}
	if list[0].Version != 1 || list[0].Name != "first" {
		t.Fatalf("unexpected first migration: %+v", list[0])
	}
	if list[1].Version != 2 || list[1].Name != "second" {
		t.Fatalf("unexpected second migration: %+v", list[1])
	}

	lfChecksum := sha256Hex([]byte("SELECT 1;\n"))
	if list[0].Checksum != lfChecksum {
		t.Fatalf("expected CRLF-normalized checksum %s, got %s", lfChecksum, list[0].Checksum)
	}
}

func TestLoadMigrationsRejectsDuplicateVersion(t *testing.T) {
	fsys := fstest.MapFS{
		"000001_alpha.up.sql": {Data: []byte("SELECT 1;")},
		"000001_beta.up.sql":  {Data: []byte("SELECT 2;")},
	}

	_, err := LoadMigrations(fsys)
	if err == nil || !strings.Contains(err.Error(), "duplicate migration version") {
		t.Fatalf("expected duplicate version error, got %v", err)
	}
}

func TestLoadMigrationsRejectsInvalidFilename(t *testing.T) {
	fsys := fstest.MapFS{
		"invalid.up.sql": {Data: []byte("SELECT 1;")},
	}

	_, err := LoadMigrations(fsys)
	if err == nil || !strings.Contains(err.Error(), "invalid migration filename") {
		t.Fatalf("expected invalid filename error, got %v", err)
	}
}

func TestVerifyImmutabilityDetectsModifiedMigration(t *testing.T) {
	migrations := []Migration{
		{Version: 1, Name: "init", Checksum: "new-checksum"},
	}
	applied := map[int64]appliedRecord{
		1: {version: 1, name: "init", checksum: "original-checksum", appliedAt: time.Now().UTC()},
	}

	err := verifyImmutability(migrations, applied)
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("expected checksum mismatch error, got %v", err)
	}
}

func TestVerifyImmutabilityDetectsMissingAppliedMigration(t *testing.T) {
	applied := map[int64]appliedRecord{
		1: {version: 1, name: "init", checksum: "abc", appliedAt: time.Now().UTC()},
	}

	err := verifyImmutability(nil, applied)
	if err == nil || !strings.Contains(err.Error(), "missing from migration files") {
		t.Fatalf("expected missing applied migration error, got %v", err)
	}
}
