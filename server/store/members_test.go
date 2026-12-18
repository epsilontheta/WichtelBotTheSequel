package store

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func openMembersDb(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "members.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestSchemaUpAddsShowMembers(t *testing.T) {
	db := openMembersDb(t)
	// parties table before show_members existed
	_, err := db.Exec(`
		CREATE TABLE parties (
			id INTEGER PRIMARY KEY UNIQUE NOT NULL,
			created INTEGER NOT NULL,
			state INTEGER NOT NULL,
			key STRING NOT NULL,
			blacklist BOOLEAN DEFAULT FALSE
		);
		INSERT INTO parties (created, state, key) VALUES (1, 0, 'OLDPARTY');`)
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 2; i++ {
		if err := SchemaUp(db); err != nil {
			t.Fatalf("SchemaUp run %d: %v", i+1, err)
		}
	}

	party, err := FindPartyByKey("OLDPARTY", db)
	if err != nil {
		t.Fatal(err)
	}
	if !party.ShowMembers {
		t.Error("existing party hides its members after the migration")
	}
}

func TestShowMembersPersists(t *testing.T) {
	db := openMembersDb(t)
	if err := SchemaUp(db); err != nil {
		t.Fatal(err)
	}
	party, err := CreateParty(db)
	if err != nil {
		t.Fatal(err)
	}
	user, err := CreateUser(db, party.Id, "Anna", "pw", "", Moderator)
	if err != nil {
		t.Fatal(err)
	}

	byKey, err := FindPartyByKey(party.Key, db)
	if err != nil {
		t.Fatal(err)
	}
	if !byKey.ShowMembers {
		t.Fatal("new party hides its members")
	}

	byKey.ShowMembers = false
	if err := byKey.Update(db); err != nil {
		t.Fatal(err)
	}

	reread, err := FindPartyByKey(party.Key, db)
	if err != nil {
		t.Fatal(err)
	}
	withUser, err := FindUserWithPartyFast(db, user.Id)
	if err != nil {
		t.Fatal(err)
	}
	if reread.ShowMembers || withUser.Party.ShowMembers {
		t.Errorf("ShowMembers after update: by key %v, with user %v, want false",
			reread.ShowMembers, withUser.Party.ShowMembers)
	}
}
