package store

import (
	"database/sql"
	"errors"
	"math/rand"
	"time"
)

type GameState int

const (
	Created GameState = iota
	Joining
	Played
)

type Party struct {
	Id        int64
	Created   int64
	Key       string
	State     GameState
	Blacklist bool
	// members can see each other's names; the moderator always can
	ShowMembers bool
	Users       *[]User
}

type ExpirySettings struct {
	CreatedTimeoutDuration time.Duration
	JoiningTimeoutDuration time.Duration
	PlayedTimeoutDuration  time.Duration
}

// Timeout is how long after its creation a party in this state is deleted.
func (e *ExpirySettings) Timeout(state GameState) time.Duration {
	switch state {
	case Created:
		return e.CreatedTimeoutDuration
	case Joining:
		return e.JoiningTimeoutDuration
	default:
		return e.PlayedTimeoutDuration
	}
}

// Longest is the most time any party is kept.
func (e *ExpirySettings) Longest() time.Duration {
	return max(e.CreatedTimeoutDuration, e.JoiningTimeoutDuration, e.PlayedTimeoutDuration)
}

// DeletedAt is when a party in its current state gets deleted.
func (e *ExpirySettings) DeletedAt(party Party) time.Time {
	return time.Unix(party.Created, 0).Add(e.Timeout(party.State))
}

func FindPartyByID(id int64, db *sql.DB) (Party, error) {
	var party Party
	sql := `SELECT * FROM parties WHERE id=?`
	stmt, err := db.Prepare(sql)
	if err != nil {
		return party, err
	}

	row := stmt.QueryRow(id)
	err = row.Scan(
		&party.Id,
		&party.Created,
		&party.State,
		&party.Key,
		&party.Blacklist,
		&party.ShowMembers,
	)

	if err != nil {
		return party, err
	}

	users, err := FindUsersByPartyId(db, party.Id)
	if err == nil {
		party.Users = &users
	}

	return party, nil
}

func FindPartyByKey(key string, db *sql.DB) (Party, error) {
	var party Party
	sql := `SELECT * FROM parties WHERE key=?`
	stmt, err := db.Prepare(sql)
	if err != nil {
		return party, err
	}

	row := stmt.QueryRow(key)
	err = row.Scan(
		&party.Id,
		&party.Created,
		&party.State,
		&party.Key,
		&party.Blacklist,
		&party.ShowMembers,
	)

	if err != nil {
		return party, err
	}

	user, err := FindUsersByPartyId(db, party.Id)
	if err == nil {
		party.Users = &user
	}

	return party, nil
}

func CreateParty(db *sql.DB) (Party, error) {
	var party Party
	sql := `INSERT INTO parties (created, state, key) VALUES(?,?,?)`
	stmt, err := db.Prepare(sql)
	if err != nil {
		return party, err
	}

	party.Created = time.Now().Unix()
	party.State = Created

	party.Key, err = createRandomUniqueKey(db)
	if err != nil {
		return party, err
	}

	result, err := stmt.Exec(
		&party.Created,
		&party.State,
		&party.Key,
	)
	if err != nil {
		return party, err
	}

	party.Id, err = result.LastInsertId()
	if err != nil {
		return party, err
	}

	return party, nil
}

func (party *Party) Delete(db *sql.DB) error {
	sql := `DELETE FROM parties WHERE id = ?`
	_, err := db.Exec(sql, party.Id)
	if err != nil {
		return err
	}
	return nil
}

func (party *Party) Update(db *sql.DB) error {
	sql := `UPDATE parties SET state=?, blacklist=?, show_members=? WHERE id=?`
	stm, err := db.Prepare(sql)
	if err != nil {
		return err
	}

	_, err = stm.Exec(
		&party.State,
		&party.Blacklist,
		&party.ShowMembers,
		&party.Id,
	)

	if err != nil {
		return err
	}

	return nil
}

func (party *Party) RollPartners(db *sql.DB) error {
	users, err := FindUsersByPartyId(db, party.Id)
	if err != nil {
		return err
	}

	if len(users) < 2 {
		return errors.New("Not enough players in party")
	}

	partners, err := assignPartners(users, party.Blacklist)
	if err != nil {
		return err
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for i, user := range users {
		if _, err := tx.Exec(`UPDATE users SET partner_id=? WHERE id=?`, partners[i], user.Id); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE parties SET state=? WHERE id=?`, Played, party.Id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}

	party.State = Played
	return nil
}

// assignPartners returns the partner id for each user, so that everyone gives
// to exactly one other user and receives from exactly one. It is a bipartite
// matching in random order, so it finds an assignment whenever one exists.
func assignPartners(users []User, blacklist bool) ([]int64, error) {
	n := len(users)
	allowed := func(giver, receiver int) bool {
		if giver == receiver {
			return false
		}
		return !blacklist || users[giver].ExcludeId != users[receiver].Id
	}

	giverOf := make([]int, n)
	for i := range giverOf {
		giverOf[i] = -1
	}

	var match func(giver int, visited []bool) bool
	match = func(giver int, visited []bool) bool {
		for _, receiver := range rand.Perm(n) {
			if visited[receiver] || !allowed(giver, receiver) {
				continue
			}
			visited[receiver] = true
			if giverOf[receiver] == -1 || match(giverOf[receiver], visited) {
				giverOf[receiver] = giver
				return true
			}
		}
		return false
	}

	for _, giver := range rand.Perm(n) {
		if !match(giver, make([]bool, n)) {
			return nil, errors.New("No potential partners found, did you all blacklist the same person?")
		}
	}

	partners := make([]int64, n)
	for receiver, giver := range giverOf {
		partners[giver] = users[receiver].Id
	}
	return partners, nil
}

func filter(slice []interface{}, fn func(interface{}) bool) []interface{} {
	var out []any
	for _, item := range slice {
		if fn(item) {
			out = append(out, item)
		}
	}
	return out
}

func FindExpiredParties(expirySettings *ExpirySettings, db *sql.DB) ([]Party, error) {
	var parties []Party

	sql := `
		SELECT *
		FROM parties
		WHERE (state = 0 AND created < ?)
		OR (state = 1 AND created < ?)
		OR (state = 2 AND created < ?)`

	now := time.Now()
	result, err := db.Query(
		sql,
		now.Add(-expirySettings.CreatedTimeoutDuration).Unix(),
		now.Add(-expirySettings.JoiningTimeoutDuration).Unix(),
		now.Add(-expirySettings.PlayedTimeoutDuration).Unix(),
	)

	if err != nil {
		return parties, err
	}

	for result.Next() {
		var party Party
		err = result.Scan(
			&party.Id,
			&party.Created,
			&party.State,
			&party.Key,
			&party.Blacklist,
			&party.ShowMembers,
		)

		if err != nil {
			return parties, err
		}

		parties = append(parties, party)
	}

	return parties, nil
}

// on errors it reports true, so the caller retries
func partyKeyExists(db *sql.DB, key string) bool {
	var exists bool
	err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM parties WHERE key=?)`, key).Scan(&exists)
	return err != nil || exists
}

func createRandomUniqueKey(db *sql.DB) (string, error) {
	key := createRandomKey()
	timeout := 0
	for partyKeyExists(db, key) {
		key = createRandomKey()
		timeout++
		// practical engineering, math is hard
		if timeout > 50 {
			return "", errors.New("Server are busy")
		}
	}

	return key, nil
}

func createRandomKey() string {
	chars := "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	randomString := make([]byte, 16)
	for i := range randomString {
		randomString[i] = chars[rand.Intn(len(chars))]
	}
	return string(randomString)
}
