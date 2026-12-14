package acceptance

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
)

// rowsArgs is a read of the store: one query, read only, with its arguments.
type rowsArgs struct {
	Store, Query string
	Args         []any
}

// rowsRead is what root prints of a read; Read is true only in what readRows printed.
type rowsRead struct {
	Rows [][]any
	Read bool
}

// StoreRows reads the store as it lies on disk, through this binary run again as root (the
// store is its owner's alone, n.store D2; the scenarios run as a user that is not, n.proof
// D47): what a scenario reads there that no outside surface shows (the device a message kept,
// an outcome the redo charged, the usual gap's fit). Values come back as JSON decodes them.
// A read that fails is an error, never no rows.
func (h *H) StoreRows(query string, args ...any) ([][]any, error) {
	return rowsOf(asRoot("rows", rowsArgs{filepath.Join(h.Root, "data", "store.db"), query, args}))
}

// rowsOf is the read root printed (b), or why there is none: output that does not decode
// whole, or decodes without Read, is no read (n.proof D47).
func rowsOf(b []byte, err error) ([][]any, error) {
	var r rowsRead
	if err == nil {
		err = json.Unmarshal(b, &r)
	}
	if err == nil && !r.Read {
		err = fmt.Errorf("no read in %q", b)
	}
	return r.Rows, err
}

// readRows is StoreRows's other half, in the binary run as root: the query on the live store
// opened read-only (WAL: a reader sees the last committed state).
func readRows(store, query string, args []any) (any, error) {
	db, err := sql.Open("sqlite", "file:"+store+"?mode=ro&_pragma=busy_timeout(10000)")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rs, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	cols, err := rs.Columns()
	if err != nil {
		return nil, err
	}
	r := rowsRead{Read: true, Rows: [][]any{}}
	for rs.Next() {
		row := make([]any, len(cols))
		ptr := make([]any, len(cols))
		for i := range row {
			ptr[i] = &row[i]
		}
		if err := rs.Scan(ptr...); err != nil {
			return nil, err
		}
		for i, v := range row {
			if b, ok := v.([]byte); ok {
				row[i] = string(b)
			}
		}
		r.Rows = append(r.Rows, row)
	}
	return r, rs.Err()
}

// One is the single value a one-row, one-column read holds, as text ("" for none).
func One(rows [][]any, err error) string {
	if err != nil || len(rows) != 1 || len(rows[0]) != 1 || rows[0][0] == nil {
		return ""
	}
	return fmt.Sprint(rows[0][0])
}
