package migrations

import (
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
)

// FS embeds all versioned SQLite migration files (NNNN_description.sql).
//
//go:embed *.sql
var FS embed.FS

// Migration represents a single numbered SQL migration script.
type Migration struct {
	Version int
	Name    string
	SQL     string
}

// List returns all embedded SQL migrations sorted ascending by Version.
func List() ([]Migration, error) {
	return ListFromFS(FS)
}

// LatestVersion returns the highest embedded migration version.
func LatestVersion() (int, error) {
	migs, err := List()
	if err != nil {
		return 0, err
	}
	if len(migs) == 0 {
		return 0, nil
	}
	return migs[len(migs)-1].Version, nil
}

// ListFromFS discovers, parses, validates, and sorts NNNN_*.sql migrations from fsys.
func ListFromFS(fsys fs.FS) ([]Migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("migrations: read directory: %w", err)
	}

	seen := make(map[int]string)
	var migs []Migration

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		name := e.Name()
		version, err := parseMigrationVersion(name)
		if err != nil {
			return nil, err
		}
		if prev, dup := seen[version]; dup {
			return nil, fmt.Errorf("migrations: duplicate version %d (%s and %s)", version, prev, name)
		}
		seen[version] = name

		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("migrations: read %s: %w", name, err)
		}
		migs = append(migs, Migration{
			Version: version,
			Name:    name,
			SQL:     string(raw),
		})
	}

	sort.Slice(migs, func(i, j int) bool {
		return migs[i].Version < migs[j].Version
	})

	for i, m := range migs {
		expected := i + 1
		if m.Version != expected {
			return nil, fmt.Errorf("migrations: non-contiguous version %d in %s (expected %d)", m.Version, m.Name, expected)
		}
	}

	return migs, nil
}

func parseMigrationVersion(name string) (int, error) {
	parts := strings.SplitN(name, "_", 2)
	if len(parts) != 2 || len(parts[0]) != 4 {
		return 0, fmt.Errorf("migrations: invalid filename %q (expected NNNN_description.sql)", name)
	}
	v, err := strconv.Atoi(parts[0])
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("migrations: invalid version prefix in %q", name)
	}
	return v, nil
}
