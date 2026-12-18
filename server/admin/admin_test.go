package admin

import (
	"bytes"
	"database/sql"
	"lommix/wichtelbot/server/components"
	"lommix/wichtelbot/server/store"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type testEnv struct {
	*Env
	t   *testing.T
	out *bytes.Buffer
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "admin_test.db")
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := store.SchemaUp(db); err != nil {
		t.Fatal(err)
	}
	out := &bytes.Buffer{}
	settings := &components.Settings{ExpirySettings: store.ExpirySettings{
		CreatedTimeoutDuration: time.Hour,
		JoiningTimeoutDuration: 2 * time.Hour,
		PlayedTimeoutDuration:  3 * time.Hour,
	}}
	return &testEnv{&Env{Db: db, DbPath: dbPath, Settings: settings, Out: out}, t, out}
}

// run returns the output of one admin command.
func (e *testEnv) run(args ...string) (string, error) {
	e.out.Reset()
	err := Run(e.Env, args)
	return e.out.String(), err
}

func (e *testEnv) party(members ...string) store.Party {
	e.t.Helper()
	party, err := store.CreateParty(e.Db)
	if err != nil {
		e.t.Fatal(err)
	}
	for i, name := range members {
		role := store.DefaultUser
		if i == 0 {
			role = store.Moderator
		}
		if _, err := store.CreateUser(e.Db, party.Id, name, "pw-"+name, "notice-"+name, role); err != nil {
			e.t.Fatal(err)
		}
	}
	return party
}

func (e *testEnv) count(table string) int {
	e.t.Helper()
	var n int
	if err := e.Db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func TestUnknownCommand(t *testing.T) {
	e := newTestEnv(t)
	if _, err := e.run("nope"); err == nil {
		t.Error("unknown command: no error")
	}
	out, err := e.run("help")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range order {
		if !strings.Contains(out, name) {
			t.Errorf("help does not list %s", name)
		}
	}
}

func TestPartyShowKeepsSecrets(t *testing.T) {
	e := newTestEnv(t)
	party := e.party("Anna", "Ben", "Clara")
	// everybody drew the next member
	_, err := e.Db.Exec(`UPDATE users SET partner_id = CASE
		WHEN id = (SELECT MAX(id) FROM users WHERE party_id = ?1)
		THEN (SELECT MIN(id) FROM users WHERE party_id = ?1) ELSE id + 1 END
		WHERE party_id = ?1`, party.Id)
	if err != nil {
		t.Fatal(err)
	}

	out, err := e.run("party:show", party.Key)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Anna", "Ben", "Clara", "moderator"} {
		if !strings.Contains(out, name) {
			t.Errorf("output misses %q:\n%s", name, out)
		}
	}
	for _, secret := range []string{"pw-", "notice-"} {
		if strings.Contains(out, secret) {
			t.Errorf("output shows %q:\n%s", secret, out)
		}
	}

	if _, err := e.run("party:show", "NOPE"); err == nil {
		t.Error("unknown party: no error")
	}
}

func TestPartyList(t *testing.T) {
	e := newTestEnv(t)
	out, err := e.run("party:list")
	if err != nil || !strings.Contains(out, "no parties") {
		t.Fatalf("empty list: %q, %v", out, err)
	}

	party := e.party("Anna", "Ben")
	out, err = e.run("party:list")
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Fields(strings.Split(strings.TrimSpace(out), "\n")[1])
	if fields[0] != party.Key || fields[1] != "created" || fields[2] != "2" {
		t.Errorf("unexpected row: %q", fields)
	}
}

func TestPartyDeleteNeedsConfirmation(t *testing.T) {
	e := newTestEnv(t)
	party := e.party("Anna", "Ben")
	other := e.party("Clara")

	if _, err := e.run("party:delete", party.Key); err == nil {
		t.Fatal("delete without --yes: no error")
	}
	if e.count("parties") != 2 || e.count("users") != 3 {
		t.Fatal("delete without --yes changed the database")
	}

	if _, err := e.run("party:delete", party.Key, "--yes"); err != nil {
		t.Fatal(err)
	}
	if e.count("parties") != 1 || e.count("users") != 1 {
		t.Errorf("parties %d users %d, want 1 1", e.count("parties"), e.count("users"))
	}
	if _, err := store.FindPartyByKey(other.Key, e.Db); err != nil {
		t.Error("other party deleted")
	}
	if _, err := e.run("party:delete", "NOPE", "--yes"); err == nil {
		t.Error("unknown party: no error")
	}
}

func TestCleanup(t *testing.T) {
	e := newTestEnv(t)
	expired := e.party("Anna")
	e.party("Ben")
	old := time.Now().Add(-2 * time.Hour).Unix()
	if _, err := e.Db.Exec(`UPDATE parties SET created = ? WHERE id = ?`, old, expired.Id); err != nil {
		t.Fatal(err)
	}

	out, err := e.run("cleanup", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "would delete "+expired.Key) || e.count("parties") != 2 {
		t.Fatalf("dry run: %q, %d parties", out, e.count("parties"))
	}

	if _, err := e.run("cleanup"); err != nil {
		t.Fatal(err)
	}
	if e.count("parties") != 1 || e.count("users") != 1 {
		t.Errorf("parties %d users %d, want 1 1", e.count("parties"), e.count("users"))
	}

	out, err = e.run("cleanup")
	if err != nil || !strings.Contains(out, "nothing expired") {
		t.Errorf("second cleanup: %q, %v", out, err)
	}
}

func TestDbBackup(t *testing.T) {
	e := newTestEnv(t)
	e.party("Anna", "Ben")
	file := filepath.Join(t.TempDir(), "backup.db")

	if _, err := e.run("db:backup", file); err != nil {
		t.Fatal(err)
	}
	backup, err := sql.Open("sqlite3", file)
	if err != nil {
		t.Fatal(err)
	}
	defer backup.Close()
	var users int
	if err := backup.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&users); err != nil || users != 2 {
		t.Errorf("backup has %d users, %v", users, err)
	}

	if _, err := e.run("db:backup", file); err == nil {
		t.Error("existing file overwritten")
	}
}

func TestDbBackupDefaultsNextToDatabase(t *testing.T) {
	e := newTestEnv(t)
	if _, err := e.run("db:backup"); err != nil {
		t.Fatal(err)
	}
	backups, _ := filepath.Glob(filepath.Join(filepath.Dir(e.DbPath), "backup-*.db"))
	if len(backups) != 1 {
		t.Fatalf("found backups %v", backups)
	}
	if fi, err := os.Stat(backups[0]); err != nil || fi.Size() == 0 {
		t.Errorf("empty backup: %v", err)
	}
}

func TestStatsRejectsBadDays(t *testing.T) {
	e := newTestEnv(t)
	for _, days := range []string{"0", "-1", "x"} {
		if _, err := e.run("stats", days); err == nil {
			t.Errorf("stats %s: no error", days)
		}
	}
	if _, err := e.run("stats", "7"); err != nil {
		t.Error(err)
	}
}

func TestShortDuration(t *testing.T) {
	for _, c := range []struct {
		d    time.Duration
		want string
	}{
		{30 * time.Second, "0m"},
		{90 * time.Minute, "1h30m"},
		{50 * time.Hour, "2d2h"},
		{-90 * time.Minute, "-1h30m"},
	} {
		if got := shortDuration(c.d); got != c.want {
			t.Errorf("shortDuration(%v) = %q, want %q", c.d, got, c.want)
		}
	}
}

func TestUserPassword(t *testing.T) {
	e := newTestEnv(t)
	party := e.party("Ben")

	run := func(input string, args ...string) (string, error) {
		e.In = strings.NewReader(input)
		return e.run(append([]string{"user:password"}, args...)...)
	}
	stored := func() string {
		user, err := store.FindUserByNameAndRoomKey(e.Db, "Ben", party.Key)
		if err != nil {
			t.Fatal(err)
		}
		return user.Password
	}

	out, err := run("neu geheim\n", party.Key, "Ben")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "neu geheim") {
		t.Errorf("output shows the password: %q", out)
	}
	if ok, rehash := components.CheckPassword(stored(), "neu geheim"); !ok || rehash {
		t.Errorf("new password: ok=%v rehash=%v, want true false", ok, rehash)
	}

	before := stored()
	for _, c := range []struct{ name, input, key, user string }{
		{"unknown member", "x\n", party.Key, "Nobody"},
		{"unknown party", "x\n", "NOPE", "Ben"},
		{"empty input", "\n", party.Key, "Ben"},
		{"too long", strings.Repeat("a", 73) + "\n", party.Key, "Ben"},
	} {
		if _, err := run(c.input, c.key, c.user); err == nil {
			t.Errorf("%s: no error", c.name)
		}
	}
	if stored() != before {
		t.Error("a failed call changed the password")
	}
}

func (e *testEnv) login(key, name string) string {
	e.t.Helper()
	user, err := store.FindUserByNameAndRoomKey(e.Db, name, key)
	if err != nil {
		e.t.Fatal(err)
	}
	session, err := (&components.CookieJar{Db: e.Db}).CreateSession(user.Id)
	if err != nil {
		e.t.Fatal(err)
	}
	return session.Key
}

func TestUserLogout(t *testing.T) {
	e := newTestEnv(t)
	party := e.party("Anna", "Ben")
	e.login(party.Key, "Anna")
	e.login(party.Key, "Anna")
	ben := e.login(party.Key, "Ben")

	out, err := e.run("user:logout", party.Key, "Anna")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "ended 2 sessions") {
		t.Errorf("output: %q", out)
	}
	jar := &components.CookieJar{Db: e.Db}
	if _, ok := jar.UserIdByKey(ben); !ok || e.count("sessions") != 1 {
		t.Error("sessions of another member ended")
	}
	if _, err := e.run("user:logout", party.Key, "Nobody"); err == nil {
		t.Error("unknown member: no error")
	}
}

func TestSessionList(t *testing.T) {
	e := newTestEnv(t)
	out, err := e.run("session:list")
	if err != nil || !strings.Contains(out, "no active sessions") {
		t.Fatalf("empty list: %q, %v", out, err)
	}

	party, other := e.party("Anna", "Ben"), e.party("Clara")
	token := e.login(party.Key, "Anna")
	e.login(party.Key, "Anna")
	e.login(other.Key, "Clara")
	// expired sessions are not listed
	e.login(party.Key, "Ben")
	if _, err := e.Db.Exec(`UPDATE sessions SET expires = 1 WHERE user_id = (SELECT id FROM users WHERE name = 'Ben')`); err != nil {
		t.Fatal(err)
	}

	out, err = e.run("session:list", party.Key)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 {
		t.Fatalf("want header and one row:\n%s", out)
	}
	if !strings.HasPrefix(lines[0], "PARTY ") {
		t.Errorf("header %q, want the party column first", lines[0])
	}
	if fields := strings.Fields(lines[1]); fields[1] != "Anna" || fields[2] != "2" || fields[3] != "today" {
		t.Errorf("unexpected row %q", fields)
	}
	if strings.Contains(out, token) {
		t.Error("output shows a session token")
	}

	out, _ = e.run("session:list")
	if !strings.Contains(out, "Clara") {
		t.Errorf("all parties: Clara missing:\n%s", out)
	}
	if _, err := e.run("session:list", "NOPE"); err == nil {
		t.Error("unknown party: no error")
	}
}

func TestSessionClear(t *testing.T) {
	e := newTestEnv(t)
	party := e.party("Anna", "Ben")
	e.login(party.Key, "Anna")
	e.login(party.Key, "Ben")

	if _, err := e.run("session:clear"); err == nil || e.count("sessions") != 2 {
		t.Fatal("clear without --yes ended sessions")
	}
	out, err := e.run("session:clear", "--yes")
	if err != nil || !strings.Contains(out, "ended 2 sessions") || e.count("sessions") != 0 {
		t.Errorf("clear: %q, %v, %d left", out, err, e.count("sessions"))
	}
}

func TestCleanupExpiredSessions(t *testing.T) {
	e := newTestEnv(t)
	party := e.party("Anna", "Ben")
	e.login(party.Key, "Anna")
	e.login(party.Key, "Ben")
	if _, err := e.Db.Exec(`UPDATE sessions SET expires = 1 WHERE rowid = 1`); err != nil {
		t.Fatal(err)
	}

	out, err := e.run("cleanup", "--dry-run")
	if err != nil || !strings.Contains(out, "would delete 1 expired sessions") || e.count("sessions") != 2 {
		t.Fatalf("dry run: %q, %v, %d sessions", out, err, e.count("sessions"))
	}
	if _, err := e.run("cleanup"); err != nil || e.count("sessions") != 1 {
		t.Errorf("cleanup: %v, %d sessions", err, e.count("sessions"))
	}
	if _, err := store.FindPartyByKey(party.Key, e.Db); err != nil {
		t.Error("cleanup deleted an active party")
	}
}

func TestStatusShowsSessions(t *testing.T) {
	e := newTestEnv(t)
	e.Settings.Http.Port = 8000
	party := e.party("Anna")
	e.login(party.Key, "Anna")
	out, err := e.run("status")
	if err != nil || !strings.Contains(out, "1 active") {
		t.Errorf("status: %q, %v", out, err)
	}
}
