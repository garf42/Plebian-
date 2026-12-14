package store

import (
	"archive/tar"
	"compress/gzip"
	"database/sql"
	"io"
	"os"
	"path/filepath"
	"strings"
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

// v013Store copies tests/fixtures/v013's store (schema 17, written by v0.1.3's own code at
// 5f04db9) out of its tar into a temporary directory and returns its path.
func v013Store(t *testing.T) string {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "..", "tests", "fixtures", "v013", "state.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if err != nil {
			t.Fatalf("data/store.db in the v0.1.3 fixture: %v", err)
		}
		if filepath.Clean(h.Name) != "data/store.db" {
			continue
		}
		path := filepath.Join(t.TempDir(), "store.db")
		out, err := os.Create(path)
		if err == nil {
			_, err = io.Copy(out, tr)
			out.Close()
		}
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
}

// schemaOf is the store's schema, each table and index by its SQL, schema_version (which
// migrate makes, not a migration) left out.
func schemaOf(t *testing.T, db *sql.DB) map[string]string {
	rows, err := db.Query(`SELECT type || ' ' || name, COALESCE(sql, '') FROM sqlite_master WHERE name NOT LIKE 'sqlite_%' AND name <> 'schema_version'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		rows.Scan(&k, &v)
		out[k] = v
	}
	return out
}

// rowsOf is every row of each of the named tables, each row as its listed columns' values
// quoted, counted.
func rowsOf(t *testing.T, db *sql.DB, cols map[string][]string) map[string]int {
	out := map[string]int{}
	for table, cs := range cols {
		q := make([]string, len(cs))
		for i, c := range cs {
			q[i] = "quote(\"" + c + "\")"
		}
		rows, err := db.Query(`SELECT ` + strings.Join(q, " || ',' || ") + ` FROM "` + table + `"`)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var r string
			rows.Scan(&r)
			out[table+": "+r]++
		}
		rows.Close()
	}
	return out
}

// n.store D18 (G306): migrations only add. The migrations a v0.1.3 store ran are as v0.1.3
// ran them: run on an empty store they make the schema v0.1.3's code wrote, so none was
// edited, migration 0 among them. And the migrations since, run by Open on v0.1.3's own
// store, keep every row it held, each column it had as it had it.
func TestMigrationsOnlyAdd(t *testing.T) {
	path := v013Store(t)
	old, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	var ran int
	old.QueryRow(`SELECT MAX(v) FROM schema_version`).Scan(&ran)
	want := schemaOf(t, old)
	cols := map[string][]string{}
	for k := range want {
		if name, ok := strings.CutPrefix(k, "table "); ok {
			rows, err := old.Query(`SELECT name FROM pragma_table_info(?)`, name)
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var c string
				rows.Scan(&c)
				cols[name] = append(cols[name], c)
			}
			rows.Close()
		}
	}
	held := rowsOf(t, old, cols)
	old.Close()
	if ran == 0 || ran > len(migrations) || len(held) == 0 {
		t.Fatalf("the v0.1.3 fixture's store: schema %d, %d rows", ran, len(held))
	}

	fresh, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	for i, m := range migrations[:ran] {
		if _, err := fresh.Exec(m); err != nil {
			t.Fatalf("migration %d: %v", i+1, err)
		}
	}
	got := schemaOf(t, fresh)
	for k, w := range want {
		if got[k] != w {
			t.Errorf("migrations 1 to %d make %s as %q, v0.1.3 made it as %q", ran, k, got[k], w)
		}
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("migrations 1 to %d make %s, which v0.1.3's store does not have", ran, k)
		}
	}

	s, err := Open(path, DirBlobs{Dir: filepath.Join(filepath.Dir(path), "blobs")})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	after := rowsOf(t, s.DB, cols)
	lost := 0
	for r, n := range held {
		if after[r] < n {
			lost++
			if lost <= 3 {
				t.Errorf("migrations %d to %d lost a row v0.1.3 held: %s", ran+1, len(migrations), r)
			}
		}
	}
	if lost > 0 {
		t.Fatalf("migrations %d to %d lost %d of the %d rows v0.1.3 held", ran+1, len(migrations), lost, len(held))
	}
}
