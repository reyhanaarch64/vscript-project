package engine

import (
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

func sqliteModule(runtime *moduleRuntime) map[string]interface{} {
	return map[string]interface{}{
		"open": func(args []interface{}) (interface{}, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("std.sqlite.open(path) requires 1 argument")
			}
			path, ok := args[0].(string)
			if !ok || path == "" {
				return nil, fmt.Errorf("std.sqlite.open() path must be a non-empty string")
			}
			conn, err := sql.Open("sqlite", path)
			if err != nil {
				return nil, fmt.Errorf("failed to open SQLite database %q: %w", path, err)
			}
			conn.SetMaxOpenConns(1)
			conn.SetMaxIdleConns(1)
			if err := conn.Ping(); err != nil {
				_ = conn.Close()
				return nil, fmt.Errorf("failed to open SQLite database %q: %w", path, err)
			}
			database := &sqliteDBValue{
				conn:         conn,
				transactions: make(map[*sqliteTxValue]struct{}),
			}
			if runtime != nil {
				runtime.registerSQLiteDB(database)
			}
			return database, nil
		},
	}
}

type sqliteDBValue struct {
	conn         *sql.DB
	mu           sync.Mutex
	closed       bool
	transactions map[*sqliteTxValue]struct{}
	closeOnce    sync.Once
	closeErr     error
}

func (db *sqliteDBValue) property(name string) interface{} {
	switch name {
	case "exec":
		return func(args []interface{}) (interface{}, error) {
			query, params, err := sqliteStatementArgs("exec", args)
			if err != nil {
				return nil, err
			}
			db.mu.Lock()
			defer db.mu.Unlock()
			if db.closed {
				return nil, fmt.Errorf("SQLite database is closed")
			}
			if len(db.transactions) > 0 {
				return nil, fmt.Errorf("use the transaction handle while a transaction is active")
			}
			result, err := db.conn.Exec(query, params...)
			if err != nil {
				return nil, fmt.Errorf("SQLite exec failed: %w", err)
			}
			lastInsertID, err := result.LastInsertId()
			if err != nil {
				return nil, fmt.Errorf("failed to read last insert ID: %w", err)
			}
			rowsAffected, err := result.RowsAffected()
			if err != nil {
				return nil, fmt.Errorf("failed to read affected row count: %w", err)
			}
			return map[string]interface{}{
				"lastInsertId": float64(lastInsertID),
				"rowsAffected": float64(rowsAffected),
			}, nil
		}
	case "query":
		return func(args []interface{}) (interface{}, error) {
			query, params, err := sqliteStatementArgs("query", args)
			if err != nil {
				return nil, err
			}
			db.mu.Lock()
			defer db.mu.Unlock()
			if db.closed {
				return nil, fmt.Errorf("SQLite database is closed")
			}
			if len(db.transactions) > 0 {
				return nil, fmt.Errorf("use the transaction handle while a transaction is active")
			}
			rows, err := sqliteQueryRows(db.conn, query, params)
			if err != nil {
				return nil, err
			}
			return newGeatsArray(rows), nil
		}
	case "begin":
		return func(args []interface{}) (interface{}, error) {
			if len(args) != 0 {
				return nil, fmt.Errorf("database.begin() does not accept arguments")
			}
			return db.begin()
		}
	case "close":
		return func(args []interface{}) (interface{}, error) {
			if len(args) != 0 {
				return nil, fmt.Errorf("database.close() does not accept arguments")
			}
			return nil, db.close()
		}
	default:
		return nil
	}
}

func (db *sqliteDBValue) begin() (*sqliteTxValue, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.closed {
		return nil, fmt.Errorf("SQLite database is closed")
	}
	if len(db.transactions) > 0 {
		return nil, fmt.Errorf("SQLite database already has an active transaction")
	}
	tx, err := db.conn.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin SQLite transaction: %w", err)
	}
	transaction := &sqliteTxValue{database: db, tx: tx}
	db.transactions[transaction] = struct{}{}
	return transaction, nil
}

func (db *sqliteDBValue) close() error {
	db.closeOnce.Do(func() {
		db.mu.Lock()
		db.closed = true
		transactions := make([]*sqliteTxValue, 0, len(db.transactions))
		for transaction := range db.transactions {
			transactions = append(transactions, transaction)
		}
		db.mu.Unlock()

		var errs []error
		for _, transaction := range transactions {
			if err := transaction.finish(false); err != nil && !errors.Is(err, sql.ErrTxDone) {
				errs = append(errs, err)
			}
		}
		if err := db.conn.Close(); err != nil {
			errs = append(errs, err)
		}
		db.closeErr = errors.Join(errs...)
	})
	return db.closeErr
}

func (db *sqliteDBValue) unregisterTransaction(transaction *sqliteTxValue) {
	db.mu.Lock()
	delete(db.transactions, transaction)
	db.mu.Unlock()
}

type sqliteTxValue struct {
	database *sqliteDBValue
	tx       *sql.Tx
	mu       sync.Mutex
	done     bool
}

func (tx *sqliteTxValue) property(name string) interface{} {
	switch name {
	case "exec":
		return func(args []interface{}) (interface{}, error) {
			query, params, err := sqliteStatementArgs("exec", args)
			if err != nil {
				return nil, err
			}
			tx.mu.Lock()
			defer tx.mu.Unlock()
			if tx.done {
				return nil, fmt.Errorf("SQLite transaction has already completed")
			}
			result, err := tx.tx.Exec(query, params...)
			if err != nil {
				return nil, fmt.Errorf("SQLite transaction exec failed: %w", err)
			}
			lastInsertID, err := result.LastInsertId()
			if err != nil {
				return nil, fmt.Errorf("failed to read last insert ID: %w", err)
			}
			rowsAffected, err := result.RowsAffected()
			if err != nil {
				return nil, fmt.Errorf("failed to read affected row count: %w", err)
			}
			return map[string]interface{}{
				"lastInsertId": float64(lastInsertID),
				"rowsAffected": float64(rowsAffected),
			}, nil
		}
	case "query":
		return func(args []interface{}) (interface{}, error) {
			query, params, err := sqliteStatementArgs("query", args)
			if err != nil {
				return nil, err
			}
			tx.mu.Lock()
			defer tx.mu.Unlock()
			if tx.done {
				return nil, fmt.Errorf("SQLite transaction has already completed")
			}
			rows, err := sqliteQueryRows(tx.tx, query, params)
			if err != nil {
				return nil, err
			}
			return newGeatsArray(rows), nil
		}
	case "commit":
		return func(args []interface{}) (interface{}, error) {
			if len(args) != 0 {
				return nil, fmt.Errorf("transaction.commit() does not accept arguments")
			}
			return nil, tx.finish(true)
		}
	case "rollback":
		return func(args []interface{}) (interface{}, error) {
			if len(args) != 0 {
				return nil, fmt.Errorf("transaction.rollback() does not accept arguments")
			}
			return nil, tx.finish(false)
		}
	default:
		return nil
	}
}

func (tx *sqliteTxValue) finish(commit bool) error {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if tx.done {
		return sql.ErrTxDone
	}
	var err error
	if commit {
		err = tx.tx.Commit()
	} else {
		err = tx.tx.Rollback()
	}
	tx.done = true
	tx.database.unregisterTransaction(tx)
	return err
}

type sqliteQueryer interface {
	Query(query string, args ...interface{}) (*sql.Rows, error)
}

func sqliteStatementArgs(operation string, args []interface{}) (string, []interface{}, error) {
	if len(args) < 1 || len(args) > 2 {
		return "", nil, fmt.Errorf("database.%s(query, params?) requires 1 or 2 arguments", operation)
	}
	query, ok := args[0].(string)
	if !ok || query == "" {
		return "", nil, fmt.Errorf("SQLite query must be a non-empty string")
	}
	if len(args) == 1 {
		return query, nil, nil
	}
	values, ok := arrayValues(args[1])
	if !ok {
		return "", nil, fmt.Errorf("SQLite query parameters must be an array")
	}
	params := make([]interface{}, len(values))
	for i, value := range values {
		switch value := value.(type) {
		case nil, bool, string, int64, float64:
			params[i] = value
		case int:
			params[i] = int64(value)
		case float32:
			params[i] = float64(value)
		default:
			return "", nil, fmt.Errorf("SQLite parameter %d must be null, boolean, number, or string", i+1)
		}
	}
	return query, params, nil
}

func sqliteQueryRows(queryer sqliteQueryer, query string, params []interface{}) ([]interface{}, error) {
	rows, err := queryer.Query(query, params...)
	if err != nil {
		return nil, fmt.Errorf("SQLite query failed: %w", err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("failed to read SQLite query columns: %w", err)
	}
	result := make([]interface{}, 0)
	values := make([]interface{}, len(columns))
	destinations := make([]interface{}, len(columns))
	for i := range values {
		destinations[i] = &values[i]
	}
	for rows.Next() {
		if err := rows.Scan(destinations...); err != nil {
			return nil, fmt.Errorf("failed to read SQLite row: %w", err)
		}
		record := make(map[string]interface{}, len(columns))
		for i, column := range columns {
			value, err := sqliteResultValue(values[i])
			if err != nil {
				return nil, err
			}
			record[column] = value
		}
		result = append(result, record)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read SQLite query results: %w", err)
	}
	return result, nil
}

func sqliteResultValue(value interface{}) (interface{}, error) {
	switch value := value.(type) {
	case nil:
		return nil, nil
	case int64:
		return float64(value), nil
	case float64, bool, string:
		return value, nil
	case []byte:
		return base64.StdEncoding.EncodeToString(value), nil
	case time.Time:
		return value.Format(time.RFC3339Nano), nil
	default:
		return nil, fmt.Errorf("unsupported SQLite result type: %T", value)
	}
}

func (r *moduleRuntime) registerSQLiteDB(database *sqliteDBValue) {
	r.resourceMu.Lock()
	r.sqliteDBs = append(r.sqliteDBs, database)
	r.resourceMu.Unlock()
}

func (r *moduleRuntime) closeSQLiteDatabases() error {
	r.resourceMu.Lock()
	databases := append([]*sqliteDBValue(nil), r.sqliteDBs...)
	r.resourceMu.Unlock()
	var errs []error
	for i := len(databases) - 1; i >= 0; i-- {
		if err := databases[i].close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
