package app

import (
	"context"
	"golang.org/x/crypto/bcrypt"
	"testing"
)

func TestConfiguredOwnerPersistsAndRotatesWithoutResettingData(t *testing.T) {
	a := testApp(t, true)
	ctx := context.Background()
	hash, _ := bcrypt.GenerateFromPassword([]byte("owner-fixture-password"), 12)
	if err := a.EnsureConfiguredOwner(ctx, "fixture@example.test", "Owner", string(hash)); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := a.Store.Row(ctx, "SELECT user_id FROM bootstrap_guard WHERE id=1").Scan(&id); err != nil {
		t.Fatal(err)
	}
	a.Store.Exec(ctx, "UPDATE users SET real_credits=57 WHERE id=?", id)
	a.Store.Exec(ctx, "INSERT INTO sessions(token_hash,user_id,csrf,expires_at) VALUES(?,?,?,?)", "old-token", id, "csrf", 9999999999)
	if err := a.EnsureConfiguredOwner(ctx, "fixture@example.test", "Owner", string(hash)); err != nil {
		t.Fatal(err)
	}
	var n int
	a.Store.Row(ctx, "SELECT COUNT(*) FROM sessions WHERE user_id=?", id).Scan(&n)
	if n != 1 {
		t.Fatal("unchanged credentials revoked a session")
	}
	replacement, _ := bcrypt.GenerateFromPassword([]byte("changed-fixture-password"), 12)
	if err := a.EnsureConfiguredOwner(ctx, "fixture@example.test", "Owner", string(replacement)); err != nil {
		t.Fatal(err)
	}
	a.Store.Row(ctx, "SELECT COUNT(*) FROM sessions WHERE user_id=?", id).Scan(&n)
	if n != 0 {
		t.Fatal("old session survived credential rotation")
	}
	var credits int
	var savedID, savedHash, role string
	a.Store.Row(ctx, "SELECT id,password_hash,role,real_credits FROM users WHERE email=?", "fixture@example.test").Scan(&savedID, &savedHash, &role, &credits)
	if savedID != id || credits != 57 || role != "SUPER_ADMIN" || savedHash != string(replacement) {
		t.Fatal("owner data changed")
	}
	if err := a.EnsureConfiguredOwner(ctx, "other@example.test", "Owner", string(replacement)); err == nil {
		t.Fatal("replaced another owner")
	}
	if err := a.EnsureConfiguredOwner(ctx, "fixture@example.test", "Owner", "invalid"); err == nil {
		t.Fatal("invalid hash accepted")
	}
}
