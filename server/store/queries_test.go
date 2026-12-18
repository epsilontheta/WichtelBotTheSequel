package store

import (
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

func openQueriesDb(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "queries.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := SchemaUp(db); err != nil {
		t.Fatal(err)
	}
	return db
}

func mustParty(t *testing.T, db *sql.DB) Party {
	t.Helper()
	party, err := CreateParty(db)
	if err != nil {
		t.Fatal(err)
	}
	return party
}

func mustUser(t *testing.T, db *sql.DB, party Party, name string) User {
	t.Helper()
	user, err := CreateUser(db, party.Id, name, "pw-"+name, "notice-"+name, DefaultUser)
	if err != nil {
		t.Fatal(err)
	}
	return user
}

// every column lands in its own field, after create and after update
func TestUserColumnsRoundTrip(t *testing.T) {
	db := openQueriesDb(t)
	party := mustParty(t, db)
	partner := mustUser(t, db, party, "Ben")
	excluded := mustUser(t, db, party, "Clara")
	user := mustUser(t, db, party, "Anna")

	user.Password = "new-pw"
	user.PartnerId = partner.Id
	user.ExcludeId = excluded.Id
	user.Notice = "new notice"
	user.Role = Moderator
	if err := user.Update(db); err != nil {
		t.Fatal(err)
	}

	got, err := FindUserByNameAndRoomKey(db, "Anna", party.Key)
	if err != nil {
		t.Fatal(err)
	}
	if got.Created == 0 {
		t.Error("created not read")
	}
	user.Created = got.Created
	if !reflect.DeepEqual(got, user) {
		t.Errorf("read %+v\nwant %+v", got, user)
	}

	if _, err := FindUserByNameAndRoomKey(db, "Anna", "NOPE"); err == nil {
		t.Error("found user with a wrong party key")
	}
}

func TestDeleteUsers(t *testing.T) {
	db := openQueriesDb(t)
	party, other := mustParty(t, db), mustParty(t, db)
	anna := mustUser(t, db, party, "Anna")
	mustUser(t, db, party, "Ben")
	mustUser(t, db, other, "Clara")

	if err := anna.Delete(db); err != nil {
		t.Fatal(err)
	}
	if users, _ := FindUsersByPartyId(db, party.Id); len(users) != 1 || users[0].Name != "Ben" {
		t.Errorf("after Delete: %+v", users)
	}

	if err := DeleteUsersInParty(db, party.Id); err != nil {
		t.Fatal(err)
	}
	if users, _ := FindUsersByPartyId(db, party.Id); len(users) != 0 {
		t.Errorf("after DeleteUsersInParty: %+v", users)
	}
	if users, _ := FindUsersByPartyId(db, other.Id); len(users) != 1 {
		t.Error("DeleteUsersInParty deleted users of another party")
	}
}

func TestFindExpiredParties(t *testing.T) {
	db := openQueriesDb(t)
	expiry := &ExpirySettings{
		CreatedTimeoutDuration: 1 * time.Hour,
		JoiningTimeoutDuration: 2 * time.Hour,
		PlayedTimeoutDuration:  3 * time.Hour,
	}
	now := time.Now()
	party := func(state GameState, age time.Duration) Party {
		p := mustParty(t, db)
		p.State = state
		p.Blacklist = true
		if err := p.Update(db); err != nil {
			t.Fatal(err)
		}
		p.Created = now.Add(-age).Unix()
		if _, err := db.Exec(`UPDATE parties SET created = ? WHERE id = ?`, p.Created, p.Id); err != nil {
			t.Fatal(err)
		}
		return p
	}
	want := map[string]bool{}
	for _, c := range []struct {
		state   GameState
		age     time.Duration
		expired bool
	}{
		{Created, 30 * time.Minute, false},
		{Created, 90 * time.Minute, true},
		{Joining, 90 * time.Minute, false},
		{Joining, 150 * time.Minute, true},
		{Played, 150 * time.Minute, false},
		{Played, 4 * time.Hour, true},
	} {
		p := party(c.state, c.age)
		if c.expired {
			want[p.Key] = true
		}
	}

	expired, err := FindExpiredParties(expiry, db)
	if err != nil {
		t.Fatal(err)
	}
	if len(expired) != len(want) {
		t.Fatalf("found %d expired parties, want %d", len(expired), len(want))
	}
	for _, p := range expired {
		if !want[p.Key] || !p.Blacklist || p.Id == 0 || p.Created == 0 {
			t.Errorf("unexpected expired party %+v", p)
		}
	}
}

func TestStatsCountPerDay(t *testing.T) {
	db := openQueriesDb(t)
	for _, add := range []func(*sql.DB) error{AddGamePlayed, AddGamePlayed, AddUserRegistered} {
		if err := add(db); err != nil {
			t.Fatal(err)
		}
	}
	var rows, games, users int
	err := db.QueryRow(`SELECT COUNT(*), SUM(games_played), SUM(user_registered) FROM stats`).Scan(&rows, &games, &users)
	if err != nil {
		t.Fatal(err)
	}
	if rows != 1 || games != 2 || users != 1 {
		t.Errorf("rows %d games %d users %d, want 1 2 1", rows, games, users)
	}
}
