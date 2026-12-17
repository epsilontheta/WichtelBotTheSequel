package store

import (
	"database/sql"
	"time"
)

type UserRole int

const (
	DefaultUser UserRole = iota
	Moderator
)

type User struct {
	Id        int64
	PartyId   int64
	Created   int64
	Name      string
	Password  string
	PartnerId int64
	ExcludeId int64
	Notice    string
	Role      UserRole

	Party   *Party
	Partner *User
}

// userColumns matches the order of User.fields
const userColumns = `users.id, users.party_id, users.created, users.name, users.password,
	users.partner_id, users.exclude_id, users.notice, users.role`

func (user *User) fields() []any {
	return []any{
		&user.Id,
		&user.PartyId,
		&user.Created,
		&user.Name,
		&user.Password,
		&user.PartnerId,
		&user.ExcludeId,
		&user.Notice,
		&user.Role,
	}
}

func FindUsersByPartyId(db *sql.DB, id int64) ([]User, error) {
	var users []User
	result, err := db.Query(`SELECT `+userColumns+` FROM users WHERE party_id=?`, id)
	if err != nil {
		return users, err
	}
	defer result.Close()

	for result.Next() {
		var user User
		if err = result.Scan(user.fields()...); err != nil {
			return users, err
		}
		users = append(users, user)
	}

	return users, result.Err()
}

func FindUserByNameAndRoomKey(db *sql.DB, name string, roomKey string) (User, error) {
	var user User
	query := `SELECT ` + userColumns + ` FROM users
			  INNER JOIN parties ON users.party_id = parties.id
			  WHERE users.name = ? AND parties.key = ?;`
	err := db.QueryRow(query, name, roomKey).Scan(user.fields()...)
	return user, err
}

func CreateUser(
	db *sql.DB,
	partyId int64,
	name string,
	password string,
	notice string,
	role UserRole,
) (User, error) {
	var user User
	sql := `INSERT INTO users (party_id, created, name, password, notice, role)
			VALUES (?,?,?,?,?,?);`
	stm, err := db.Prepare(sql)
	if err != nil {
		return user, err
	}

	result, err := stm.Exec(
		partyId,
		time.Now().Unix(),
		name,
		password,
		notice,
		role,
	)
	if err != nil {
		return user, err
	}

	user.Id, _ = result.LastInsertId()
	user.PartyId = partyId
	user.Name = name
	user.Password = password
	user.Notice = notice
	user.Role = role

	return user, nil
}

func (user *User) Update(db *sql.DB) error {
	sql := `
		UPDATE users
		SET password = ?, partner_id = ?, exclude_id = ?, notice = ?, role = ?
		WHERE id=?`
	stm, err := db.Prepare(sql)
	if err != nil {
		return err
	}
	_, err = stm.Exec(
		&user.Password,
		&user.PartnerId,
		&user.ExcludeId,
		&user.Notice,
		&user.Role,
		&user.Id,
	)

	if err != nil {
		return err
	}

	return nil
}

func UpdatePassword(db *sql.DB, userId int64, hash string) error {
	_, err := db.Exec(`UPDATE users SET password = ? WHERE id = ?`, hash, userId)
	return err
}

func (user *User) Delete(db *sql.DB) error {
	sql := `DELETE FROM users WHERE id = ?`
	_, err := db.Exec(sql, user.Id)
	if err != nil {
		return err
	}
	return nil
}

func DeleteUsersInParty(db *sql.DB, sessionId int64) error {
	sql := `DELETE FROM users WHERE party_id=?`
	_, err := db.Exec(sql, sessionId)
	if err != nil {
		return err
	}
	return nil
}

// TODO: full switch
// optimizing db calls for one query per page request
func FindUserWithPartyFast(db *sql.DB, userId int64) (User, error) {
	var requestedUser User
	var members []User
	var party Party
	userMap := make(map[int64]User)
	query := `SELECT ` + userColumns + `, ` + partyColumns + `
			FROM users
			JOIN parties ON users.party_id = parties.id
			WHERE party_id = (SELECT party_id FROM users WHERE id = ?)`

	result, err := db.Query(query, userId)
	if err != nil {
		return requestedUser, err
	}
	defer result.Close()

	for result.Next() {
		var u User
		if err := result.Scan(append(u.fields(), party.fields()...)...); err != nil {
			return u, err
		}

		u.Party = &party
		members = append(members, u)
		userMap[u.Id] = u
	}
	if err := result.Err(); err != nil {
		return requestedUser, err
	}

	party.Users = &members

	requestedUser = userMap[userId]
	if requestedUser.PartnerId != 0 {
		partner := userMap[requestedUser.PartnerId]
		requestedUser.Partner = &partner
	}

	return requestedUser, nil
}
