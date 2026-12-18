package server

import (
	"database/sql"
	"lommix/wichtelbot/server/components"
	"lommix/wichtelbot/server/store"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func TestShowMembersModeratorOnly(t *testing.T) {
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "members.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := store.SchemaUp(db); err != nil {
		t.Fatal(err)
	}
	app := &AppState{Db: db, Sessions: &components.CookieJar{Db: db}}

	party, err := store.CreateParty(db)
	if err != nil {
		t.Fatal(err)
	}
	cookie := func(name string, role store.UserRole) string {
		user, err := store.CreateUser(db, party.Id, name, "pw", "", role)
		if err != nil {
			t.Fatal(err)
		}
		session, err := app.Sessions.CreateSession(user.Id)
		if err != nil {
			t.Fatal(err)
		}
		return session.Key
	}
	moderator, member := cookie("Anna", store.Moderator), cookie("Ben", store.DefaultUser)

	send := func(method, key, show string) int {
		body := url.Values{"ShowMembers": {show}}.Encode()
		request := httptest.NewRequest(method, "/members", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if key != "" {
			request.AddCookie(&http.Cookie{Name: "user", Value: key})
		}
		recorder := httptest.NewRecorder()
		app.ShowMembers(recorder, request)
		return recorder.Code
	}
	showMembers := func() bool {
		p, err := store.FindPartyByKey(party.Key, db)
		if err != nil {
			t.Fatal(err)
		}
		return p.ShowMembers
	}

	for _, c := range []struct {
		name, method, key string
		want              int
	}{
		{"member", http.MethodPost, member, http.StatusUnauthorized},
		{"no session", http.MethodPost, "", http.StatusUnauthorized},
		{"moderator GET", http.MethodGet, moderator, http.StatusMethodNotAllowed},
	} {
		if got := send(c.method, c.key, "false"); got != c.want {
			t.Errorf("%s: status %d, want %d", c.name, got, c.want)
		}
	}
	if !showMembers() {
		t.Fatal("rejected request hid the members")
	}

	if got := send(http.MethodPost, moderator, "false"); got != http.StatusOK || showMembers() {
		t.Errorf("moderator hides members: status %d, ShowMembers %v", got, showMembers())
	}
	if got := send(http.MethodPost, moderator, "true"); got != http.StatusOK || !showMembers() {
		t.Errorf("moderator shows members: status %d, ShowMembers %v", got, showMembers())
	}
}
