package statuspages_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/platform/clock"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
	"github.com/proreta-io/proreta/backend/internal/statuspages"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

// TestIntegrationMembersOnlyExcludesPasswordAndDomains: the three access modes of a page do not mix.
func TestIntegrationMembersOnlyExcludesPasswordAndDomains(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("statuspagesmembers"))
	ctx := context.Background()
	f := fixture{t: t, admin: env.AdminConn(t)}
	tenant := uuid.NewString()
	f.exec(`INSERT INTO tenants (id, slug, name) VALUES ($1, 'sp-m', 'M')`, tenant)
	f.exec(`INSERT INTO users (id, email) VALUES ($1, 'owner@example.com')`, owner)
	svc := statuspages.NewService(env.Pool(t, env.APIURL, 8), statuspages.Options{Clock: clock.NewFake(time.Now().UTC())})
	a := ownerOf(tenant)
	yes := true
	field := func(err error, name string) {
		t.Helper()
		var verr *validation.Error
		if !errors.As(err, &verr) || len(verr.Fields) != 1 || verr.Fields[0].Field != name {
			t.Fatalf("want a validation error on %q, got %v", name, err)
		}
	}

	page, err := svc.Create(ctx, a, statuspages.CreateInput{Slug: "members-a", Title: "A"})
	if err != nil {
		t.Fatal(err)
	}
	pw := "correct horse battery"
	if err := svc.SetPassword(ctx, a, page.ID, &pw); err != nil {
		t.Fatal(err)
	}
	_, err = svc.Update(ctx, a, page.ID, statuspages.UpdateInput{MembersOnly: &yes})
	field(err, "membersOnly") // a password is set
	if err := svc.SetPassword(ctx, a, page.ID, nil); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Update(ctx, a, page.ID, statuspages.UpdateInput{MembersOnly: &yes})
	if err != nil || !got.MembersOnly {
		t.Fatalf("members only: %+v %v", got, err)
	}
	field(svc.SetPassword(ctx, a, page.ID, &pw), "password")
	_, err = svc.AddDomain(ctx, a, page.ID, "status.example.com")
	field(err, "host")

	no := false
	if got, err = svc.Update(ctx, a, page.ID, statuspages.UpdateInput{MembersOnly: &no}); err != nil || got.MembersOnly {
		t.Fatalf("switching off: %+v %v", got, err)
	}
}
