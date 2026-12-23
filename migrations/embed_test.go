package migrations

import (
	"testing"
	"testing/fstest"
)

func TestEmbeddedMigrationsValid(t *testing.T) {
	migs, err := List()
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(migs) == 0 {
		t.Fatal("expected at least one embedded migration")
	}
	latest, err := LatestVersion()
	if err != nil {
		t.Fatalf("LatestVersion failed: %v", err)
	}
	if latest != migs[len(migs)-1].Version {
		t.Fatalf("LatestVersion mismatch: got %d, want %d", latest, migs[len(migs)-1].Version)
	}
}

func TestListFromFSValidation(t *testing.T) {
	t.Run("valid_ordered", func(t *testing.T) {
		fsys := fstest.MapFS{
			"0002_second.sql": {Data: []byte("SELECT 2;")},
			"0001_first.sql":  {Data: []byte("SELECT 1;")},
		}
		migs, err := ListFromFS(fsys)
		if err != nil {
			t.Fatalf("ListFromFS failed: %v", err)
		}
		if len(migs) != 2 || migs[0].Version != 1 || migs[1].Version != 2 {
			t.Fatalf("unexpected migrations order: %+v", migs)
		}
	})

	t.Run("duplicate_version", func(t *testing.T) {
		fsys := fstest.MapFS{
			"0001_a.sql": {Data: []byte("SELECT 1;")},
			"0001_b.sql": {Data: []byte("SELECT 1;")},
		}
		if _, err := ListFromFS(fsys); err == nil {
			t.Fatal("expected error for duplicate version")
		}
	})

	t.Run("gap_in_versions", func(t *testing.T) {
		fsys := fstest.MapFS{
			"0001_a.sql": {Data: []byte("SELECT 1;")},
			"0003_c.sql": {Data: []byte("SELECT 3;")},
		}
		if _, err := ListFromFS(fsys); err == nil {
			t.Fatal("expected error for non-contiguous versions")
		}
	})

	t.Run("invalid_prefix", func(t *testing.T) {
		fsys := fstest.MapFS{
			"1_bad.sql": {Data: []byte("SELECT 1;")},
		}
		if _, err := ListFromFS(fsys); err == nil {
			t.Fatal("expected error for invalid version prefix")
		}
	})
}
