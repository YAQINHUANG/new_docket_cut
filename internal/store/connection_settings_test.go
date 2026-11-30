package store

import (
	"path/filepath"
	"testing"
)

func TestSQLiteSettingsOnNewConnections(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "project #1.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	// Force the pooled connection used for startup to close. Each new
	// connection needs the same foreign-key and busy-timeout settings.
	st.db.SetMaxIdleConns(0)
	for i := 1; i <= 2; i++ {
		conn, err := st.db.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		var foreignKeys, busyTimeout int
		err1 := conn.QueryRowContext(t.Context(), "PRAGMA foreign_keys").Scan(&foreignKeys)
		err2 := conn.QueryRowContext(t.Context(), "PRAGMA busy_timeout").Scan(&busyTimeout)
		conn.Close()
		if err1 != nil || err2 != nil || foreignKeys != 1 || busyTimeout != 5000 {
			t.Fatalf("connection %d: foreign_keys=%d busy_timeout=%d (%v, %v)", i, foreignKeys, busyTimeout, err1, err2)
		}
	}
}
