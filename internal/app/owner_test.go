package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOwnerTransferPreservesAccountAndRejectsUnsafeImports(t *testing.T) {
	ctx := context.Background()
	source, target := testApp(t, true), testApp(t, true)
	owner, _ := accountUser(t, source, "SUPER_ADMIN")
	path := filepath.Join(t.TempDir(), "owner-transfer.json")
	if err := target.Store.RequireOwner(ctx); err == nil {
		t.Fatal("missing owner accepted")
	}
	if err := source.ExportOwner(ctx, path); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("transfer permissions are not private")
	}
	if err := source.ExportOwner(ctx, path); err == nil {
		t.Fatal("existing transfer overwritten")
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if err := target.ImportOwner(ctx, path); err == nil {
		t.Fatal("publicly readable transfer accepted")
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	if err := target.ImportOwner(ctx, path); err != nil {
		t.Fatal(err)
	}
	if err := target.Store.RequireOwner(ctx); err != nil {
		t.Fatal(err)
	}
	var sourceHash, targetHash, targetID string
	if err := source.Store.Row(ctx, "SELECT password_hash FROM users WHERE id=?", owner.ID).Scan(&sourceHash); err != nil {
		t.Fatal(err)
	}
	if err := target.Store.Row(ctx, "SELECT id,password_hash FROM users WHERE role='SUPER_ADMIN'").Scan(&targetID, &targetHash); err != nil {
		t.Fatal(err)
	}
	if targetID != owner.ID || targetHash != sourceHash {
		t.Fatal("owner identity or password hash changed")
	}
	if _, err := target.Store.Exec(ctx, "UPDATE users SET real_credits=9 WHERE id=?", owner.ID); err != nil {
		t.Fatal(err)
	}
	if err := target.ImportOwner(ctx, path); err != nil {
		t.Fatal(err)
	}
	var credits, grants int
	if err := target.Store.Row(ctx, "SELECT real_credits FROM users WHERE id=?", owner.ID).Scan(&credits); err != nil {
		t.Fatal(err)
	}
	if err := target.Store.Row(ctx, "SELECT COUNT(*) FROM credit_ledger WHERE user_id=?", owner.ID).Scan(&grants); err != nil {
		t.Fatal(err)
	}
	if credits != 9 || grants != 1 {
		t.Fatal("re-import reset credits or duplicated grants")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var bundle OwnerTransfer
	if err := json.Unmarshal(raw, &bundle); err != nil {
		t.Fatal(err)
	}
	bundle.Email = "different@example.test"
	raw, err = json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := target.ImportOwner(ctx, path); err == nil {
		t.Fatal("conflicting owner replaced existing identity")
	}
}

func TestOriginalOwnerProtectedFromOtherSuperAdmin(t *testing.T) {
	a := testApp(t, true)
	owner, _ := accountUser(t, a, "SUPER_ADMIN")
	actor, token := accountUser(t, a, "USER")
	if _, err := a.Store.Exec(context.Background(), "UPDATE users SET role='SUPER_ADMIN' WHERE id=?", actor.ID); err != nil {
		t.Fatal(err)
	}
	actor.Role = "SUPER_ADMIN"
	for _, input := range []map[string]any{
		{"id": owner.ID, "role": "USER", "enabled": true},
		{"id": owner.ID, "role": "SUPER_ADMIN", "enabled": false},
	} {
		w := request(a, "POST", "/api/admin/users", input, actor, token, "")
		if w.Code != 403 || !strings.Contains(w.Body.String(), "OWNER_PROTECTED") {
			t.Fatalf("owner access changed: %d %s", w.Code, w.Body)
		}
	}
	if err := a.Store.RequireOwner(context.Background()); err != nil {
		t.Fatal(err)
	}
}
