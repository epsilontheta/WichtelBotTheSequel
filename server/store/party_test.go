package store

import (
	"database/sql"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func TestPartyKeyExists(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := SchemaUp(db); err != nil {
		t.Fatal(err)
	}

	party, err := CreateParty(db)
	if err != nil {
		t.Fatal(err)
	}
	if !partyKeyExists(db, party.Key) {
		t.Errorf("key %s of an existing party reported as free", party.Key)
	}
	if partyKeyExists(db, "not-a-party-key") {
		t.Error("unused key reported as taken")
	}
}
