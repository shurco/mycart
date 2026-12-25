package queries

import (
	"testing"

	"github.com/shurco/mycart/internal/models"
)

func TestWAFIPLists_Roundtrip(t *testing.T) {
	db, ctx := bootstrap(t)

	empty, err := db.GetWAFIPLists(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if empty.Allow == nil || empty.Block == nil || len(empty.Allow)+len(empty.Block) != 0 {
		t.Fatalf("unset lists must be empty non-nil slices: %+v", empty)
	}

	want := &models.WAFIPLists{
		Allow: []models.WAFIPSource{{ID: "a", URL: "https://a.example/l", Entries: 3, LastOK: 10, LastTry: 11}},
		Block: []models.WAFIPSource{{ID: "b", URL: "https://b.example/l", LastError: "boom"}},
	}
	// Twice: the second write must update the row, not collide with it.
	for range 2 {
		if err := db.SetWAFIPLists(ctx, want); err != nil {
			t.Fatal(err)
		}
	}
	got, err := db.GetWAFIPLists(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Allow[0] != want.Allow[0] || got.Block[0] != want.Block[0] {
		t.Errorf("got %+v want %+v", got, want)
	}
}

func TestInstall_EnablesWAFInDetection(t *testing.T) {
	db, ctx := bootstrap(t)
	before, err := GetSettingByGroup[models.WAF](ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	if before.Enabled {
		t.Fatal("an installation that predates the WAF must have it off")
	}

	if err := db.Install(ctx, &models.Install{Email: "a@example.com", Password: "strongpass", Domain: "example.com"}); err != nil {
		t.Fatal(err)
	}
	after, err := GetSettingByGroup[models.WAF](ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	if !after.Enabled || after.Mode != models.WAFModeDetection {
		t.Errorf("new install: %+v", after)
	}
}
