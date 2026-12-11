package migration

import (
	"context"
	"fmt"
	"regexp"

	"go.laravel.com/db"
)

var validTableName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// TimestampType returns the cross-DB timestamp column type per DOMAIN-MODEL.md §7.1.
func TimestampType(ctx context.Context) string {
	if db.From(ctx).Dialect() == db.Postgres {
		return "TIMESTAMPTZ"
	}
	return "TEXT"
}

// JSONType returns the cross-DB JSON column type per DOMAIN-MODEL.md §7.1.
func JSONType(ctx context.Context) string {
	if db.From(ctx).Dialect() == db.Postgres {
		return "JSONB"
	}
	return "TEXT"
}

// CreateAppendOnlyTriggers installs database-level UPDATE/DELETE rejection triggers
// compatible with both SQLite and PostgreSQL (SSOT: DOMAIN-MODEL.md §6.3 & §7.2).
func CreateAppendOnlyTriggers(ctx context.Context, table string) error {
	if !validTableName.MatchString(table) {
		return fmt.Errorf("invalid table name for append-only trigger: %q", table)
	}

	switch db.From(ctx).Dialect() {
	case db.SQLite:
		stmts := []string{
			fmt.Sprintf(`CREATE TRIGGER trg_%s_no_update
BEFORE UPDATE ON %s
BEGIN
	SELECT RAISE(ABORT, 'append_only_violation: update forbidden on %s');
END`, table, table, table),
			fmt.Sprintf(`CREATE TRIGGER trg_%s_no_delete
BEFORE DELETE ON %s
BEGIN
	SELECT RAISE(ABORT, 'append_only_violation: delete forbidden on %s');
END`, table, table, table),
		}
		for _, stmt := range stmts {
			if _, err := db.Exec(ctx, stmt); err != nil {
				return err
			}
		}
		return nil

	case db.Postgres:
		fnSQL := `CREATE OR REPLACE FUNCTION mosaic_reject_append_only() RETURNS trigger AS $$
BEGIN
	RAISE EXCEPTION 'append_only_violation: % forbidden on %', TG_OP, TG_TABLE_NAME;
END;
$$ LANGUAGE plpgsql`
		if _, err := db.Exec(ctx, fnSQL); err != nil {
			return err
		}
		trgSQL := fmt.Sprintf(`CREATE TRIGGER trg_%s_append_only
BEFORE UPDATE OR DELETE ON %s
FOR EACH ROW EXECUTE FUNCTION mosaic_reject_append_only()`, table, table)
		_, err := db.Exec(ctx, trgSQL)
		return err

	default:
		return fmt.Errorf("unsupported database dialect for append-only triggers: %v", db.From(ctx).Dialect())
	}
}
