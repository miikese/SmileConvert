package app

import (
	"context"
	"golang.org/x/crypto/bcrypt"
	"testing"
)

func TestDeploymentBootstrapPreservesExistingOwner(t *testing.T) {
	a := testApp(t, true)
	ctx := context.Background()
	if err := a.EnsureInitialOwner(ctx, "owner-fixture@example.test", "Fixture owner", "private-fixture-password-123"); err != nil {
		t.Fatal(err)
	}
	if err := a.EnsureInitialOwner(ctx, "different@example.test", "Changed owner", "replacement-fixture-password"); err != nil {
		t.Fatal(err)
	}
	var email, hash string
	if err := a.Store.Row(ctx, "SELECT u.email,u.password_hash FROM users u JOIN bootstrap_guard b ON b.user_id=u.id WHERE b.id=1").Scan(&email, &hash); err != nil {
		t.Fatal(err)
	}
	if email != "owner-fixture@example.test" || bcrypt.CompareHashAndPassword([]byte(hash), []byte("private-fixture-password-123")) != nil {
		t.Fatal("bootstrap replaced an existing owner")
	}
	if err := a.Store.RequireOwner(ctx); err != nil {
		t.Fatal(err)
	}
}
