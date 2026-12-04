package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestSQLiteQueriesAndTransactions(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "geats.sqlite")
	resultPath := filepath.Join(t.TempDir(), "result.json")
	source := fmt.Sprintf(`
import std from "std:sqlite";
import std from "std:fs";
import std from "std:json";
let db = std.sqlite.open(%q);
db.exec("CREATE TABLE entries (id INTEGER PRIMARY KEY, name TEXT, score REAL, active BOOLEAN, note TEXT)");
let inserted = db.exec("INSERT INTO entries (name, score, active, note) VALUES (?, ?, ?, ?)", ["alice", 9.5, true, null]);
let tx = db.begin();
tx.exec("INSERT INTO entries (name, score, active) VALUES (?, ?, ?)", ["rolled back", 1, false]);
tx.rollback();
let committed = db.begin();
committed.exec("INSERT INTO entries (name, score, active) VALUES (?, ?, ?)", ["bob", 7, false]);
committed.commit();
let result = {
    "inserted": inserted,
    "rows": db.query("SELECT id, name, score, active, note FROM entries ORDER BY id"),
    "blob": db.query("SELECT X'0102' AS data")
};
std.fs.writeFile(%q, std.json.encode(result));
db.close();
`, databasePath, resultPath)

	if err := Run(source, "sqlite.gts"); err != nil {
		t.Fatal(err)
	}
	encoded, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]interface{}
	if err := json.Unmarshal(encoded, &result); err != nil {
		t.Fatal(err)
	}
	inserted := result["inserted"].(map[string]interface{})
	rows := result["rows"].([]interface{})
	first := rows[0].(map[string]interface{})
	second := rows[1].(map[string]interface{})
	blob := result["blob"].([]interface{})[0].(map[string]interface{})
	if inserted["lastInsertId"] != float64(1) || inserted["rowsAffected"] != float64(1) {
		t.Fatalf("unexpected exec result: %#v", inserted)
	}
	if len(rows) != 2 || first["name"] != "alice" || first["score"] != 9.5 ||
		first["active"] != float64(1) || first["note"] != nil ||
		second["name"] != "bob" || second["active"] != float64(0) {
		t.Fatalf("unexpected query rows: %#v", rows)
	}
	if blob["data"] != "AQI=" {
		t.Fatalf("BLOB should be returned as base64, got %#v", blob["data"])
	}

	uncommitted := fmt.Sprintf(`
import std from "std:sqlite";
let db = std.sqlite.open(%q);
let tx = db.begin();
tx.exec("INSERT INTO entries (name, score, active) VALUES (?, ?, ?)", ["uncommitted", 0, false]);
`, databasePath)
	if err := Run(uncommitted, "sqlite-uncommitted.gts"); err != nil {
		t.Fatal(err)
	}

	countPath := filepath.Join(t.TempDir(), "count.json")
	verify := fmt.Sprintf(`
import std from "std:sqlite";
import std from "std:fs";
import std from "std:json";
let db = std.sqlite.open(%q);
std.fs.writeFile(%q, std.json.encode(db.query("SELECT COUNT(*) AS count FROM entries")));
`, databasePath, countPath)
	if err := Run(verify, "sqlite-verify.gts"); err != nil {
		t.Fatal(err)
	}
	count, err := os.ReadFile(countPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(count) != `[{"count":2}]` {
		t.Fatalf("runtime cleanup should roll back uncommitted transaction, got %s", count)
	}
}

func TestSQLiteRejectsInvalidInputsAndActiveDatabaseOperations(t *testing.T) {
	if err := Run(`import std from "std:sqlite"; std.sqlite.open("");`, "sqlite-empty-path.gts"); err == nil {
		t.Fatal("expected empty database path to be rejected")
	}
	if err := Run(`
import std from "std:sqlite";
let db = std.sqlite.open(":memory:");
let tx = db.begin();
db.exec("SELECT 1");
`, "sqlite-active-transaction.gts"); err == nil {
		t.Fatal("expected database operations to require the active transaction handle")
	}
}
