package identity

import (
	"os"
	"testing"
)

// testArgon are cheap argon2id parameters (the minimum memory for one lane): the tests hash many
// passwords, under -race, and the OWASP parameters made hashing the bulk of their run time.
// TestPasswordRoundTrip still hashes with, and checks, the production parameters.
var testArgon = argonParams{memory: 8, time: 1, threads: 1}

func TestMain(m *testing.M) {
	argon.Store(&testArgon)
	h, err := HashPassword("dummy password for timing")
	if err != nil {
		panic(err)
	}
	DummyHash = h // a miss still costs what a wrong password costs, at the test parameters
	os.Exit(m.Run())
}

// useArgon makes HashPassword use p until the test ends. Not for parallel tests.
func useArgon(t *testing.T, p argonParams) {
	old := argon.Swap(&p)
	t.Cleanup(func() { argon.Store(old) })
}
