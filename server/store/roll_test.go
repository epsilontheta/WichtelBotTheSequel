package store

import (
	"math/rand"
	"testing"
)

func testUsers(n int, excludes []int) []User {
	users := make([]User, n)
	for i := range users {
		users[i].Id = int64(i + 1)
		if excludes != nil && excludes[i] >= 0 {
			users[i].ExcludeId = int64(excludes[i] + 1)
		}
	}
	return users
}

func checkAssignment(t *testing.T, users []User, partners []int64, blacklist bool) {
	t.Helper()
	received := map[int64]bool{}
	for i, p := range partners {
		if p == users[i].Id {
			t.Fatalf("user %d drew themselves", users[i].Id)
		}
		if blacklist && p == users[i].ExcludeId {
			t.Fatalf("user %d drew their excluded user %d", users[i].Id, p)
		}
		if received[p] {
			t.Fatalf("user %d drawn twice", p)
		}
		received[p] = true
	}
}

// possible reports by brute force whether a valid assignment exists
func possible(users []User, blacklist bool) bool {
	n := len(users)
	used := make([]bool, n)
	var try func(giver int) bool
	try = func(giver int) bool {
		if giver == n {
			return true
		}
		for r := 0; r < n; r++ {
			if used[r] || r == giver || (blacklist && users[giver].ExcludeId == users[r].Id) {
				continue
			}
			used[r] = true
			if try(giver + 1) {
				return true
			}
			used[r] = false
		}
		return false
	}
	return try(0)
}

func TestAssignPartnersFindsAssignmentWhenPossible(t *testing.T) {
	for run := 0; run < 5000; run++ {
		n := 2 + rand.Intn(6)
		excludes := make([]int, n)
		for i := range excludes {
			excludes[i] = rand.Intn(n+1) - 1 // -1: nobody excluded
		}
		users := testUsers(n, excludes)

		partners, err := assignPartners(users, true)
		if possible(users, true) != (err == nil) {
			t.Fatalf("excludes %v: possible=%v, err=%v", excludes, possible(users, true), err)
		}
		if err == nil {
			checkAssignment(t, users, partners, true)
		}
	}
}

func TestAssignPartnersLargeParty(t *testing.T) {
	for run := 0; run < 200; run++ {
		users := testUsers(100, rand.Perm(100))
		partners, err := assignPartners(users, true)
		if err != nil {
			t.Fatal(err)
		}
		checkAssignment(t, users, partners, true)
	}
}

func TestAssignPartnersImpossible(t *testing.T) {
	// two users excluding each other
	if _, err := assignPartners(testUsers(2, []int{1, 0}), true); err == nil {
		t.Error("two users excluding each other: expected an error")
	}
	// everyone else excludes user 3
	if _, err := assignPartners(testUsers(3, []int{2, 2, -1}), true); err == nil {
		t.Error("user nobody may draw: expected an error")
	}
	// the same party works without the blacklist
	if _, err := assignPartners(testUsers(3, []int{2, 2, -1}), false); err != nil {
		t.Error(err)
	}
}
