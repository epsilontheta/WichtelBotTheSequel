package server

import (
	"database/sql"
	"lommix/wichtelbot/server/components"
	"lommix/wichtelbot/server/store"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

// templates and snippets load relative to the repository root
func TestMain(m *testing.M) {
	if err := os.Chdir(".."); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

type partyFixture struct {
	app           *AppState
	open, played  store.Party
	member, other string // session keys
}

func newPartyFixture(t *testing.T) *partyFixture {
	t.Helper()
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "party.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := store.SchemaUp(db); err != nil {
		t.Fatal(err)
	}
	tmpl, snippets := &components.Templates{}, &components.Snippets{}
	if err := tmpl.Load(); err != nil {
		t.Fatal(err)
	}
	if err := snippets.Load(); err != nil {
		t.Fatal(err)
	}
	f := &partyFixture{app: &AppState{Db: db, Templates: tmpl, Snippets: snippets, Sessions: &components.CookieJar{Db: db}, Settings: &components.Settings{}, Mode: Prod}}

	newParty := func() store.Party {
		party, err := store.CreateParty(db)
		if err != nil {
			t.Fatal(err)
		}
		return party
	}
	login := func(party store.Party, name string) string {
		user, err := store.CreateUser(db, party.Id, name, "pw", "", store.DefaultUser)
		if err != nil {
			t.Fatal(err)
		}
		session, err := f.app.Sessions.CreateSession(user.Id)
		if err != nil {
			t.Fatal(err)
		}
		return session.Key
	}

	f.open, f.played = newParty(), newParty()
	f.played.State = store.Played
	if err := f.played.Update(db); err != nil {
		t.Fatal(err)
	}
	f.member = login(f.open, "Anna")
	f.other = login(newParty(), "Ben")
	return f
}

func (f *partyFixture) get(handler http.HandlerFunc, method, path, session string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, nil)
	if session != "" {
		request.AddCookie(&http.Cookie{Name: "user", Value: session})
	}
	recorder := httptest.NewRecorder()
	handler(recorder, request)
	return recorder
}

func TestOldLinksRedirectToParty(t *testing.T) {
	f := newPartyFixture(t)
	for _, c := range []struct {
		handler  http.HandlerFunc
		path     string
		code     int
		location string
	}{
		{f.app.Join, "/join/KEY", http.StatusMovedPermanently, "/party/KEY"},
		{f.app.Login, "/login/KEY", http.StatusMovedPermanently, "/party/KEY"},
		{f.app.Login, "/login/", http.StatusMovedPermanently, "/party/"},
		{f.app.Login, "/login", http.StatusMovedPermanently, "/party/"},
		{f.app.Profile, "/profile", http.StatusSeeOther, "/party/"},
	} {
		r := f.get(c.handler, http.MethodGet, c.path, "")
		if r.Code != c.code || r.Header().Get("Location") != c.location {
			t.Errorf("GET %s: %d %q, want %d %q", c.path, r.Code, r.Header().Get("Location"), c.code, c.location)
		}
	}
}

func TestPartyPage(t *testing.T) {
	f := newPartyFixture(t)

	r := f.get(f.app.Party, http.MethodGet, "/party/", f.member)
	if r.Code != http.StatusSeeOther || r.Header().Get("Location") != "/party/"+f.open.Key {
		t.Errorf("own party: %d %q", r.Code, r.Header().Get("Location"))
	}
	if r := f.get(f.app.Party, http.MethodPost, "/party/"+f.open.Key, ""); r.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", r.Code)
	}

	const (
		room  = `id="user-detail"`
		forms = `id="party-forms"`
		join  = `hx-post="/register"`
		login = `hx-post="/login"`
	)
	for _, c := range []struct {
		name, path, session string
		want, notWant       []string
	}{
		{"no key", "/party/", "", []string{forms, join, login, `name="RoomKey" required`}, []string{room}},
		{"guest", "/party/" + f.open.Key, "", []string{join, login, `value="` + f.open.Key + `"`}, []string{room}},
		{"member", "/party/" + f.open.Key, f.member, []string{room}, []string{forms}},
		{"member of another party", "/party/" + f.open.Key, f.other, []string{join, login}, []string{room}},
		{"played party", "/party/" + f.played.Key, "", []string{login}, []string{join, room}},
		{"unknown party", "/party/NOPE", "", []string{forms}, []string{join, login, room}},
	} {
		r := f.get(f.app.Party, http.MethodGet, c.path, c.session)
		body := r.Body.String()
		if r.Code != http.StatusOK {
			t.Errorf("%s: status %d", c.name, r.Code)
			continue
		}
		for _, s := range c.want {
			if !strings.Contains(body, s) {
				t.Errorf("%s: page misses %s", c.name, s)
			}
		}
		for _, s := range c.notWant {
			if strings.Contains(body, s) {
				t.Errorf("%s: page shows %s", c.name, s)
			}
		}
	}
}
