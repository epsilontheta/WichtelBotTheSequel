// Package admin implements `wichtelbot admin`, a small maintenance CLI. It
// works directly on the database, so it can run next to a live server.
//
// It deliberately never prints passwords, notices or partner assignments:
// the admin must not be able to spoil the secret santa.
package admin

import (
	"bufio"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"lommix/wichtelbot/server/components"
	"lommix/wichtelbot/server/store"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"
)

type command struct {
	usage string
	help  string
	run   func(env *Env, args []string) error
}

type Env struct {
	Db       *sql.DB
	DbPath   string
	Settings *components.Settings
	In       io.Reader
	Out      io.Writer
}

var commands map[string]command
var order = []string{"status", "stats", "party:list", "party:show", "party:delete", "user:password", "user:logout", "session:list", "session:clear", "cleanup", "db:backup"}

func init() {
	commands = map[string]command{
		"status":        {"status", "settings, database and party overview", status},
		"stats":         {"stats [days]", "games played and users registered per day (default 30 days)", stats},
		"party:list":    {"party:list", "all parties with state, size and expiry", partyList},
		"party:show":    {"party:show <key>", "members of a party (names and roles only)", partyShow},
		"party:delete":  {"party:delete <key> --yes", "delete a party and all its users", partyDelete},
		"user:password": {"user:password <key> <name>", "set a member's password, read from the terminal or stdin", userPassword},
		"user:logout":   {"user:logout <key> <name>", "end all sessions of a member", userLogout},
		"session:list":  {"session:list [key]", "members with active sessions, of all parties or one", sessionList},
		"session:clear": {"session:clear --yes", "end all sessions, everybody has to log in again", sessionClear},
		"cleanup":       {"cleanup [--dry-run]", "delete expired parties and sessions now instead of waiting for the server", cleanup},
		"db:backup":     {"db:backup [file]", "consistent copy of the database, safe while the server runs (default db/backup-<time>.db)", dbBackup},
	}
}

// Run executes `admin <command> [args]`.
func Run(env *Env, args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		usage(env.Out)
		return nil
	}
	cmd, ok := commands[args[0]]
	if !ok {
		usage(os.Stderr)
		return fmt.Errorf("unknown admin command %q", args[0])
	}
	return cmd.run(env, args[1:])
}

func usage(out io.Writer) {
	fmt.Fprintln(out, "usage: wichtelbot admin <command>")
	fmt.Fprintln(out)
	w := tabwriter.NewWriter(out, 0, 0, 3, ' ', 0)
	for _, name := range order {
		fmt.Fprintf(w, "  %s\t%s\n", commands[name].usage, commands[name].help)
	}
	w.Flush()
}

// ----------------------------------
// helpers

var stateNames = map[store.GameState]string{
	store.Created: "created",
	store.Joining: "joining",
	store.Played:  "played",
}

func stateName(s store.GameState) string {
	if name, ok := stateNames[s]; ok {
		return name
	}
	return strconv.Itoa(int(s))
}

func (env *Env) timeout(s store.GameState) time.Duration {
	e := env.Settings.ExpirySettings
	switch s {
	case store.Created:
		return e.CreatedTimeoutDuration
	case store.Joining:
		return e.JoiningTimeoutDuration
	default:
		return e.PlayedTimeoutDuration
	}
}

type partyRow struct {
	store.Party
	Members int
}

func (env *Env) parties() ([]partyRow, error) {
	rows, err := env.Db.Query(`
		SELECT p.id, p.created, p.state, p.key, p.blacklist, COUNT(u.id)
		FROM parties p LEFT JOIN users u ON u.party_id = p.id
		GROUP BY p.id ORDER BY p.created`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []partyRow
	for rows.Next() {
		var p partyRow
		err = rows.Scan(&p.Id, &p.Created, &p.State, &p.Key, &p.Blacklist, &p.Members)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func age(unix int64) string {
	return shortDuration(time.Since(time.Unix(unix, 0)))
}

func shortDuration(d time.Duration) string {
	neg := d < 0
	if neg {
		d = -d
	}
	var s string
	switch {
	case d >= 24*time.Hour:
		s = fmt.Sprintf("%dd%dh", int(d.Hours())/24, int(d.Hours())%24)
	case d >= time.Hour:
		s = fmt.Sprintf("%dh%dm", int(d.Hours()), int(d.Minutes())%60)
	default:
		s = fmt.Sprintf("%dm", int(d.Minutes()))
	}
	if neg {
		return "-" + s
	}
	return s
}

func (env *Env) expiresIn(p store.Party) string {
	left := time.Until(time.Unix(p.Created, 0).Add(env.timeout(p.State)))
	if left <= 0 {
		return "expired"
	}
	return shortDuration(left)
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// ----------------------------------
// commands

func status(env *Env, _ []string) error {
	s := env.Settings
	w := tabwriter.NewWriter(env.Out, 0, 0, 2, ' ', 0)

	fmt.Fprintf(w, "database\t%s\n", env.DbPath)
	if fi, err := os.Stat(env.DbPath); err == nil {
		fmt.Fprintf(w, "database size\t%.1f KiB\n", float64(fi.Size())/1024)
	}
	fmt.Fprintf(w, "http port\t%d\n", s.Http.Port)
	if s.Https != nil {
		fmt.Fprintf(w, "https port\t%d (cert %s)\n", s.Https.Port, s.Https.SslCertPath)
	} else {
		fmt.Fprintf(w, "https\toff\n")
	}
	fmt.Fprintf(w, "expiry created/joining/played\t%s / %s / %s\n",
		shortDuration(s.ExpirySettings.CreatedTimeoutDuration),
		shortDuration(s.ExpirySettings.JoiningTimeoutDuration),
		shortDuration(s.ExpirySettings.PlayedTimeoutDuration))

	parties, err := env.parties()
	if err != nil {
		w.Flush()
		return fmt.Errorf("reading parties (did you run `wichtelbot init`?): %w", err)
	}
	byState := map[store.GameState]int{}
	users, expired := 0, 0
	for _, p := range parties {
		byState[p.State]++
		users += p.Members
		if env.expiresIn(p.Party) == "expired" {
			expired++
		}
	}
	fmt.Fprintf(w, "parties\t%d (created %d, joining %d, played %d, expired %d)\n",
		len(parties), byState[store.Created], byState[store.Joining], byState[store.Played], expired)
	fmt.Fprintf(w, "users\t%d\n", users)
	fmt.Fprintf(w, "sessions\t%d active\n", env.activeSessions(`1`))

	var games, registered sql.NullInt64
	env.Db.QueryRow(`SELECT SUM(games_played), SUM(user_registered) FROM stats`).Scan(&games, &registered)
	fmt.Fprintf(w, "all time\t%d games played, %d users registered\n", games.Int64, registered.Int64)
	return w.Flush()
}

func stats(env *Env, args []string) error {
	days := 30
	if len(args) > 0 {
		n, err := strconv.Atoi(args[0])
		if err != nil || n < 1 {
			return fmt.Errorf("days must be a positive number")
		}
		days = n
	}
	now := time.Now()
	since := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -days+1)

	rows, err := env.Db.Query(`
		SELECT created, games_played, user_registered FROM stats
		WHERE created >= ? ORDER BY created`, since.Unix())
	if err != nil {
		return err
	}
	defer rows.Close()

	w := tabwriter.NewWriter(env.Out, 0, 0, 3, ' ', tabwriter.AlignRight)
	fmt.Fprintln(w, "day\tgames\tusers\t")
	var games, users int64
	for rows.Next() {
		var day, g, u int64
		if err := rows.Scan(&day, &g, &u); err != nil {
			return err
		}
		games += g
		users += u
		fmt.Fprintf(w, "%s\t%d\t%d\t\n", time.Unix(day, 0).Format("2006-01-02"), g, u)
	}
	fmt.Fprintf(w, "total (%dd)\t%d\t%d\t\n", days, games, users)
	return w.Flush()
}

func partyList(env *Env, _ []string) error {
	parties, err := env.parties()
	if err != nil {
		return err
	}
	if len(parties) == 0 {
		fmt.Fprintln(env.Out, "no parties")
		return nil
	}
	w := tabwriter.NewWriter(env.Out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "KEY\tSTATE\tMEMBERS\tBLACKLIST\tAGE\tEXPIRES IN")
	for _, p := range parties {
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%s\t%s\n",
			p.Key, stateName(p.State), p.Members, onOff(p.Blacklist), age(p.Created), env.expiresIn(p.Party))
	}
	return w.Flush()
}

func partyShow(env *Env, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: party:show <key>")
	}
	party, err := store.FindPartyByKey(args[0], env.Db)
	if err != nil {
		return fmt.Errorf("party %q not found", args[0])
	}

	w := tabwriter.NewWriter(env.Out, 0, 0, 2, ' ', 0)
	fmt.Fprintf(w, "key\t%s\n", party.Key)
	fmt.Fprintf(w, "state\t%s\n", stateName(party.State))
	fmt.Fprintf(w, "blacklist\t%s\n", onOff(party.Blacklist))
	fmt.Fprintf(w, "created\t%s (%s ago)\n", time.Unix(party.Created, 0).Format(time.DateTime), age(party.Created))
	fmt.Fprintf(w, "expires in\t%s\n", env.expiresIn(party))
	w.Flush()

	fmt.Fprintln(env.Out)
	w = tabwriter.NewWriter(env.Out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tROLE\tJOINED")
	if party.Users != nil {
		for _, u := range *party.Users {
			role := "member"
			if u.Role == store.Moderator {
				role = "moderator"
			}
			fmt.Fprintf(w, "%s\t%s\t%s ago\n", u.Name, role, age(u.Created))
		}
	}
	return w.Flush()
}

func deleteParty(env *Env, p store.Party) error {
	if err := store.DeleteUsersInParty(env.Db, p.Id); err != nil {
		return err
	}
	return p.Delete(env.Db)
}

func userPassword(env *Env, args []string) error {
	if len(args) != 2 {
		return errors.New("usage: user:password <key> <name>")
	}
	user, err := store.FindUserByNameAndRoomKey(env.Db, args[1], args[0])
	if err != nil {
		return fmt.Errorf("no member %q in party %q", args[1], args[0])
	}
	password, err := env.readPassword()
	if err != nil {
		return err
	}
	hash, err := components.HashPassword(password)
	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		return errors.New("password too long, at most 72 bytes")
	}
	if err != nil {
		return err
	}
	if err := store.UpdatePassword(env.Db, user.Id, hash); err != nil {
		return err
	}
	fmt.Fprintf(env.Out, "password of %s in party %s changed, all their sessions ended\n", user.Name, args[0])
	return nil
}

// readPassword asks twice without echo on a terminal, else reads one line.
func (env *Env) readPassword() (string, error) {
	if f, ok := env.In.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		fmt.Fprint(env.Out, "new password: ")
		first, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(env.Out)
		if err != nil {
			return "", err
		}
		fmt.Fprint(env.Out, "again: ")
		second, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(env.Out)
		if err != nil {
			return "", err
		}
		if string(first) != string(second) {
			return "", errors.New("passwords do not match")
		}
		if len(first) == 0 {
			return "", errors.New("empty password")
		}
		return string(first), nil
	}

	line, err := bufio.NewReader(env.In).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return "", errors.New("empty password")
	}
	return line, nil
}

func partyDelete(env *Env, args []string) error {
	var key string
	yes := false
	for _, a := range args {
		if a == "--yes" {
			yes = true
		} else {
			key = a
		}
	}
	if key == "" {
		return errors.New("usage: party:delete <key> --yes")
	}
	party, err := store.FindPartyByKey(key, env.Db)
	if err != nil {
		return fmt.Errorf("party %q not found", key)
	}
	var members int
	env.Db.QueryRow(`SELECT COUNT(*) FROM users WHERE party_id = ?`, party.Id).Scan(&members)
	if !yes {
		return fmt.Errorf("this deletes party %s with %d members, repeat with --yes", key, members)
	}
	if err := deleteParty(env, party); err != nil {
		return err
	}
	fmt.Fprintf(env.Out, "deleted party %s with %d members\n", key, members)
	return nil
}

func cleanup(env *Env, args []string) error {
	dry := len(args) > 0 && args[0] == "--dry-run"
	expired, err := store.FindExpiredParties(&env.Settings.ExpirySettings, env.Db)
	if err != nil {
		return err
	}
	now := time.Now().Unix()
	var sessions int
	env.Db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE expires <= ?`, now).Scan(&sessions)
	if len(expired) == 0 && sessions == 0 {
		fmt.Fprintln(env.Out, "nothing expired")
		return nil
	}

	verb := "deleted"
	if dry {
		verb = "would delete"
	}
	for _, p := range expired {
		if !dry {
			if err := deleteParty(env, p); err != nil {
				return err
			}
		}
		fmt.Fprintf(env.Out, "%s %s (%s, %s old)\n", verb, p.Key, stateName(p.State), age(p.Created))
	}
	if sessions > 0 {
		if !dry {
			if _, err := store.DeleteExpiredSessions(env.Db, now); err != nil {
				return err
			}
		}
		fmt.Fprintf(env.Out, "%s %d expired sessions\n", verb, sessions)
	}
	return nil
}

func dbBackup(env *Env, args []string) error {
	if len(args) > 1 {
		return errors.New("usage: db:backup [file]")
	}
	// default lands next to the database: the only place the service user may write
	file := filepath.Join(filepath.Dir(env.DbPath), "backup-"+time.Now().Format("20060102-150405")+".db")
	if len(args) == 1 {
		file = args[0]
	}
	if _, err := os.Stat(file); err == nil {
		return fmt.Errorf("%s already exists", file)
	}
	// VACUUM INTO writes a consistent snapshot, even while the server writes
	if _, err := env.Db.Exec(`VACUUM INTO ?`, file); err != nil {
		return err
	}
	fmt.Fprintf(env.Out, "backup written to %s\n", file)
	return nil
}

// ----------------------------------
// sessions

// activeSessions counts the sessions that match a condition on sessions s.
func (env *Env) activeSessions(where string, args ...any) int {
	var n int
	args = append([]any{time.Now().Unix()}, args...)
	env.Db.QueryRow(`SELECT COUNT(*) FROM sessions s WHERE s.expires > ? AND `+where, args...).Scan(&n)
	return n
}

// lastSeen is accurate to a day: visits extend a session at most once a day.
func lastSeen(expires int64) string {
	seen := time.Unix(expires, 0).Add(-components.SessionTimeout)
	days := int(time.Since(seen).Hours() / 24)
	if days < 1 {
		return "today"
	}
	return fmt.Sprintf("%dd ago", days)
}

func userLogout(env *Env, args []string) error {
	if len(args) != 2 {
		return errors.New("usage: user:logout <key> <name>")
	}
	user, err := store.FindUserByNameAndRoomKey(env.Db, args[1], args[0])
	if err != nil {
		return fmt.Errorf("no member %q in party %q", args[1], args[0])
	}
	n := env.activeSessions(`s.user_id = ?`, user.Id)
	if err := store.DeleteSessionsOfUser(env.Db, user.Id); err != nil {
		return err
	}
	fmt.Fprintf(env.Out, "ended %d sessions of %s in party %s\n", n, user.Name, args[0])
	return nil
}

func sessionList(env *Env, args []string) error {
	if len(args) > 1 {
		return errors.New("usage: session:list [key]")
	}
	query := `
		SELECT p.key, u.name, COUNT(*), MAX(s.expires)
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		JOIN parties p ON p.id = u.party_id
		WHERE s.expires > ?`
	params := []any{time.Now().Unix()}
	if len(args) == 1 {
		if _, err := store.FindPartyByKey(args[0], env.Db); err != nil {
			return fmt.Errorf("party %q not found", args[0])
		}
		query += ` AND p.key = ?`
		params = append(params, args[0])
	}
	query += ` GROUP BY u.id ORDER BY p.created, u.name`

	rows, err := env.Db.Query(query, params...)
	if err != nil {
		return err
	}
	defer rows.Close()

	w := tabwriter.NewWriter(env.Out, 0, 0, 2, ' ', 0)
	found := false
	for rows.Next() {
		var key, name string
		var count int
		var expires int64
		if err := rows.Scan(&key, &name, &count, &expires); err != nil {
			return err
		}
		if !found {
			fmt.Fprintln(w, "PARTY\tNAME\tSESSIONS\tLAST SEEN")
			found = true
		}
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\n", key, name, count, lastSeen(expires))
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !found {
		fmt.Fprintln(env.Out, "no active sessions")
		return nil
	}
	return w.Flush()
}

func sessionClear(env *Env, args []string) error {
	n := env.activeSessions(`1`)
	if len(args) != 1 || args[0] != "--yes" {
		return fmt.Errorf("this ends %d sessions, repeat with --yes", n)
	}
	if _, err := env.Db.Exec(`DELETE FROM sessions`); err != nil {
		return err
	}
	fmt.Fprintf(env.Out, "ended %d sessions\n", n)
	return nil
}
