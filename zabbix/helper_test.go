package zabbix

import (
	"errors"
	"testing"
)

func TestSqlError(t *testing.T) {
	for msg, want := range map[string]bool{
		"-32500 (Application error.): SQL statement execution has failed": true,
		"DBEXECUTE_ERROR": true,
		"-32500 (Application error.): Database error occurred.":          true,
		"-32602 (Invalid params.): Invalid parameter \"/1/trends\"":      false,
		"-32500 (Application error.): No permissions to referred object": false,
	} {
		if got := sqlError(errors.New(msg)); got != want {
			t.Errorf("sqlError(%q) = %v, want %v", msg, got, want)
		}
	}
}

func TestRetryOnSQLError(t *testing.T) {
	calls := 0
	err := retryOnSQLError(func() error {
		calls++
		if calls < 3 {
			return errors.New("-32500 (Application error.): Database error occurred.")
		}
		return nil
	})
	if err != nil || calls != 3 {
		t.Fatalf("expected success after 3 calls, got err=%v calls=%d", err, calls)
	}

	calls = 0
	err = retryOnSQLError(func() error {
		calls++
		return errors.New("-32602 (Invalid params.): bad parameter")
	})
	if err == nil || calls != 1 {
		t.Fatalf("a non-database error must not be retried, got err=%v calls=%d", err, calls)
	}
}
