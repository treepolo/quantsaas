package main

import (
	"database/sql"
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"quantsaas/internal/saas/config"
	"quantsaas/internal/saas/store"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// coreTables lists core user, market data, dataset, strategy, and gene tables.
// Heavy recomputable cache/path/evaluation tables (e.g. backtest_path_blocks,
// compute_cache_entries, research_evaluation_points, kline_inverse_*) are skipped.
var defaultCoreTables = []string{
	"users",
	"strategy_templates",
	"strategy_instances",
	"portfolio_states",
	"runtime_states",
	"spot_lots",
	"trade_records",
	"spot_executions",
	"daily_execution_snapshots",
	"gene_records",
	"gene_observations",
	"research_instruments",
	"k_lines",
	"k_line_observation_metadata",
	"dataset_metadata",
	"market_series",
	"market_data_versions",
	"market_data_version_bars",
	"market_data_version_sources",
	"research_datasets",
	"research_dataset_series",
	"tw_disposition_events",
}

func main() {
	pgDSN := flag.String("pg", "host=127.0.0.1 user=quantsaas password=quantsaas dbname=quantsaas port=5432 sslmode=disable TimeZone=Asia/Taipei", "PostgreSQL DSN")
	sqlitePath := flag.String("sqlite", "data/quantsaas.db", "Target SQLite path")
	batchSize := flag.Int("batch", 20000, "Rows per SQLite transaction")
	onlyCore := flag.Bool("core", true, "Migrate only core tables (skip recomputable caches/backtest path blocks)")
	tablesFlag := flag.String("tables", "", "Optional comma-separated list of specific tables to migrate")
	flag.Parse()

	startAll := time.Now()

	log.Printf("[pg2sqlite] Opening target SQLite: %s", *sqlitePath)
	targetStore, err := store.NewDB(config.DatabaseConfig{
		Driver: "sqlite",
		DSN:    *sqlitePath,
	})
	if err != nil {
		log.Fatalf("open target sqlite: %v", err)
	}
	sqliteDB, err := targetStore.DB.DB()
	if err != nil {
		log.Fatalf("unwrap sqlite sql.DB: %v", err)
	}
	defer sqliteDB.Close()

	log.Printf("[pg2sqlite] Connecting to source PostgreSQL...")
	pgGorm, err := gorm.Open(postgres.Open(*pgDSN), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		log.Fatalf("open source postgres: %v", err)
	}
	pgDB, err := pgGorm.DB()
	if err != nil {
		log.Fatalf("unwrap postgres sql.DB: %v", err)
	}
	defer pgDB.Close()
	if err := pgDB.Ping(); err != nil {
		log.Fatalf("ping postgres: %v", err)
	}

	for _, pragma := range []string{
		"PRAGMA foreign_keys = OFF;",
		"PRAGMA synchronous = OFF;",
		"PRAGMA journal_mode = MEMORY;",
		"PRAGMA temp_store = MEMORY;",
		"PRAGMA cache_size = -128000;",
	} {
		if _, err := sqliteDB.Exec(pragma); err != nil {
			log.Fatalf("exec %s: %v", pragma, err)
		}
	}

	sqliteTables, err := listSQLiteTables(sqliteDB)
	if err != nil {
		log.Fatalf("list sqlite tables: %v", err)
	}
	pgTableList, err := listPGTables(pgDB)
	if err != nil {
		log.Fatalf("list postgres tables: %v", err)
	}
	pgTablesSet := make(map[string]bool, len(pgTableList))
	for _, t := range pgTableList {
		pgTablesSet[t] = true
	}

	var targets []string
	if strings.TrimSpace(*tablesFlag) != "" {
		for _, raw := range strings.Split(*tablesFlag, ",") {
			t := strings.TrimSpace(raw)
			if t != "" && pgTablesSet[t] && sqliteTables[t] {
				targets = append(targets, t)
			}
		}
	} else if *onlyCore {
		for _, t := range defaultCoreTables {
			if pgTablesSet[t] && sqliteTables[t] {
				targets = append(targets, t)
			}
		}
	} else {
		for _, t := range pgTableList {
			if sqliteTables[t] {
				targets = append(targets, t)
			}
		}
	}

	log.Printf("[pg2sqlite] Migrating %d tables (core=%v, batch=%d)...", len(targets), *onlyCore, *batchSize)
	var totalRows int64
	for _, tbl := range targets {
		n, err := migrateTable(pgDB, sqliteDB, tbl, *batchSize)
		if err != nil {
			log.Fatalf("migrate table %q: %v", tbl, err)
		}
		totalRows += n
	}

	for _, pragma := range []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA synchronous = NORMAL;",
		"PRAGMA foreign_keys = ON;",
		"PRAGMA wal_checkpoint(TRUNCATE);",
	} {
		if _, err := sqliteDB.Exec(pragma); err != nil {
			log.Printf("[pg2sqlite] warning exec %s: %v", pragma, err)
		}
	}

	log.Printf("[pg2sqlite] Done! Migrated %d tables, %d total rows in %s.",
		len(targets), totalRows, time.Since(startAll).Round(time.Millisecond))
}

func listSQLiteTables(db *sql.DB) (map[string]bool, error) {
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out[name] = true
	}
	return out, rows.Err()
}

func listPGTables(db *sql.DB) ([]string, error) {
	rows, err := db.Query(`SELECT table_name FROM information_schema.tables WHERE table_schema='public' AND table_type='BASE TABLE' ORDER BY table_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

func listSQLiteCols(db *sql.DB, table string) (map[string]bool, error) {
	rows, err := db.Query(fmt.Sprintf(`PRAGMA table_info("%s")`, table))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		out[name] = true
	}
	return out, rows.Err()
}

func listPGCols(db *sql.DB, table string) ([]string, error) {
	rows, err := db.Query(`SELECT column_name FROM information_schema.columns WHERE table_schema='public' AND table_name=$1 ORDER BY ordinal_position`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

func migrateTable(pgDB, sqliteDB *sql.DB, table string, batchSize int) (int64, error) {
	t0 := time.Now()
	sqliteCols, err := listSQLiteCols(sqliteDB, table)
	if err != nil {
		return 0, err
	}
	pgCols, err := listPGCols(pgDB, table)
	if err != nil {
		return 0, err
	}
	var cols []string
	for _, c := range pgCols {
		if sqliteCols[c] {
			cols = append(cols, c)
		}
	}
	if len(cols) == 0 {
		return 0, nil
	}

	var pgCount int64
	if err := pgDB.QueryRow(fmt.Sprintf(`SELECT COUNT(*) FROM public."%s"`, table)).Scan(&pgCount); err != nil {
		return 0, fmt.Errorf("count pg rows: %w", err)
	}

	if _, err := sqliteDB.Exec(fmt.Sprintf(`DELETE FROM "%s"`, table)); err != nil {
		return 0, fmt.Errorf("clear sqlite table: %w", err)
	}
	if pgCount == 0 {
		log.Printf("[pg2sqlite]   %-30s 0 rows", table)
		return 0, nil
	}

	log.Printf("[pg2sqlite]   %-30s copying %d rows...", table, pgCount)

	quotedCols := make([]string, len(cols))
	placeholders := make([]string, len(cols))
	for i, c := range cols {
		quotedCols[i] = fmt.Sprintf(`"%s"`, c)
		placeholders[i] = "?"
	}
	selectSQL := fmt.Sprintf(`SELECT %s FROM public."%s"`, strings.Join(quotedCols, ", "), table)
	insertSQL := fmt.Sprintf(`INSERT INTO "%s" (%s) VALUES (%s)`, table, strings.Join(quotedCols, ", "), strings.Join(placeholders, ", "))

	rows, err := pgDB.Query(selectSQL)
	if err != nil {
		return 0, fmt.Errorf("query pg: %w", err)
	}
	defer rows.Close()

	tx, err := sqliteDB.Begin()
	if err != nil {
		return 0, err
	}
	stmt, err := tx.Prepare(insertSQL)
	if err != nil {
		_ = tx.Rollback()
		return 0, err
	}

	rawVals := make([]any, len(cols))
	scanPtrs := make([]any, len(cols))
	for i := range rawVals {
		scanPtrs[i] = &rawVals[i]
	}

	var copied int64
	inBatch := 0
	for rows.Next() {
		if err := rows.Scan(scanPtrs...); err != nil {
			stmt.Close()
			_ = tx.Rollback()
			return copied, fmt.Errorf("scan row %d: %w", copied, err)
		}
		for i, v := range rawVals {
			if b, ok := v.([]byte); ok {
				rawVals[i] = string(b)
			}
		}
		if _, err := stmt.Exec(rawVals...); err != nil {
			stmt.Close()
			_ = tx.Rollback()
			return copied, fmt.Errorf("insert row %d: %w", copied, err)
		}
		copied++
		inBatch++
		if inBatch >= batchSize {
			stmt.Close()
			if err := tx.Commit(); err != nil {
				return copied, fmt.Errorf("commit batch: %w", err)
			}
			if copied%100000 == 0 {
				log.Printf("[pg2sqlite]     %s: %d / %d rows (%s)", table, copied, pgCount, time.Since(t0).Round(time.Millisecond))
			}
			tx, err = sqliteDB.Begin()
			if err != nil {
				return copied, err
			}
			stmt, err = tx.Prepare(insertSQL)
			if err != nil {
				_ = tx.Rollback()
				return copied, err
			}
			inBatch = 0
		}
	}
	if err := rows.Err(); err != nil {
		stmt.Close()
		_ = tx.Rollback()
		return copied, err
	}
	stmt.Close()
	if err := tx.Commit(); err != nil {
		return copied, fmt.Errorf("final commit: %w", err)
	}

	var sqliteCount int64
	if err := sqliteDB.QueryRow(fmt.Sprintf(`SELECT COUNT(*) FROM "%s"`, table)).Scan(&sqliteCount); err != nil {
		return copied, fmt.Errorf("verify count: %w", err)
	}
	if sqliteCount != pgCount {
		return copied, fmt.Errorf("row count mismatch: pg=%d sqlite=%d", pgCount, sqliteCount)
	}

	log.Printf("[pg2sqlite]   %-30s %8d rows OK (%s)", table, sqliteCount, time.Since(t0).Round(time.Millisecond))
	return sqliteCount, nil
}
