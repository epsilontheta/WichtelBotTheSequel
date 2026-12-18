package server

import (
	"database/sql"
	"lommix/wichtelbot/server/components"
	"lommix/wichtelbot/server/store"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func TestLogoutOnlyByPost(t *testing.T) {
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "logout.db"))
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
	user, err := store.CreateUser(db, party.Id, "Anna", "pw", "", store.Moderator)
	if err != nil {
		t.Fatal(err)
	}
	session, err := app.Sessions.CreateSession(user.Id)
	if err != nil {
		t.Fatal(err)
	}

	logout := func(method string) int {
		request := httptest.NewRequest(method, "/logout", nil)
		request.AddCookie(&http.Cookie{Name: "user", Value: session.Key})
		recorder := httptest.NewRecorder()
		app.Logout(recorder, request)
		return recorder.Code
	}

	// a link to /logout on another site must not log anyone out
	if code := logout(http.MethodGet); code != http.StatusMethodNotAllowed {
		t.Errorf("GET: status %d, want 405", code)
	}
	if _, ok := app.Sessions.UserIdByKey(session.Key); !ok {
		t.Fatal("GET ended the session")
	}

	if code := logout(http.MethodPost); code != http.StatusOK {
		t.Errorf("POST: status %d, want 200", code)
	}
	if _, ok := app.Sessions.UserIdByKey(session.Key); ok {
		t.Error("POST kept the session")
	}
}
