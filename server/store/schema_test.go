package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// D16 (n.store): a store records each migration by its place in the list, so a place that
// changes nothing (held for a migration to come) is recorded as run, and a migration later
// put there never runs on that store. Each migration, run in order on an empty store,
// changes the schema.
func TestEveryMigrationChangesTheSchema(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	schema := func() string {
		rows, err := db.Query(`SELECT type || ' ' || name || ' ' || COALESCE(sql, '') FROM sqlite_master ORDER BY type, name`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out string
		for rows.Next() {
			var l string
			rows.Scan(&l)
			out += l + "\n"
		}
		return out
	}
	before := schema()
	for i, m := range migrations {
		if _, err := db.Exec(m); err != nil {
			t.Fatalf("migration %d: %v", i+1, err)
		}
		after := schema()
		if after == before {
			t.Errorf("migration %d changes no schema: a store records it as run, so a migration later put in its place never runs there", i+1)
		}
		before = after
	}
}
