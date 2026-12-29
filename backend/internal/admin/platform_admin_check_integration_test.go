package admin_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/proreta-io/proreta/backend/internal/admin"
	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/mail"
	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/plans"
	"github.com/proreta-io/proreta/backend/internal/platform/crypto"
	"github.com/proreta-io/proreta/backend/internal/platform/uuidv7"
	"github.com/proreta-io/proreta/backend/internal/platformsettings"
	"github.com/proreta-io/proreta/backend/internal/projects"
	"github.com/proreta-io/proreta/backend/internal/specula"
	"github.com/proreta-io/proreta/backend/internal/statuspages"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

// Every method of the service that takes an Actor must be refused by the database when the actor
// is not a platform admin, without the help of the api middleware. The methods are found by
// reflection, so a new one is covered (or fails here) on its own.
func TestEveryOperationChecksThePlatformAdminInTheDatabase(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("admincheck"))
	pool := env.Pool(t, env.APIURL, 4)
	authSvc, err := auth.NewService(pool, auth.Options{SessionTTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	keys, err := crypto.NewKeyring(map[string][]byte{"k1": bytes.Repeat([]byte{7}, 32)}, "k1")
	if err != nil {
		t.Fatal(err)
	}
	settings := mail.NewSettings(pool, keys, slog.New(slog.DiscardHandler))
	svc, err := admin.NewService(pool, authSvc, admin.Options{
		Registerer: prometheus.NewRegistry(), Projects: projects.NewService(pool), Plans: plans.NewService(pool),
		Channels: notify.NewService(pool, keys, nil, "https://proreta.example.com"), Specula: specula.NewService(pool),
		StatusPages: statuspages.NewService(pool, statuspages.Options{}), Registration: platformsettings.NewRegistration(pool, false, nil),
		Mail: mail.NewQueue(keys, settings, prometheus.NewRegistry()), Settings: settings,
	})
	if err != nil {
		t.Fatal(err)
	}

	// The actor owns the organization: only the platform-admin flag is missing.
	org, owner := uuidv7.New(), uuidv7.New()
	conn := env.AdminConn(t)
	pgtest.MustExec(t, conn,
		`INSERT INTO tenants (id, slug, name, plan_key) VALUES ('`+org.String()+`', 'acme', 'Acme', 'internal')`,
		`INSERT INTO users (id, email) VALUES ('`+owner.String()+`', 'owner@example.com')`,
		`INSERT INTO memberships (tenant_id, user_id, role) VALUES ('`+org.String()+`', '`+owner.String()+`', 'owner')`)

	suspended := admin.StatusSuspended
	// Arguments that pass the validation in front of the database call; the rest are zero values.
	args := map[string][]any{
		"CreateTenant":                {admin.TenantCreate{Name: "New", OwnerEmail: "new@example.com"}},
		"CreatePlan":                  {"gold", "Gold", plans.Limits{}},
		"UpdatePlan":                  {"gold", "Gold", plans.Limits{}},
		"UpdateEmailConnection":       {admin.EmailConnectionInput{Host: "smtp.example.com", Port: 587, TLS: "starttls", From: "proreta@example.com"}},
		"UpdateTenant":                {org, admin.TenantUpdate{Status: &suspended}},
		"SetStatusPageDomainDisabled": {org, true, "abuse report"},
		"SendTestEmail":               {"to@example.com"},
	}
	ctx := context.Background()
	v := reflect.ValueOf(svc)
	checked := 0
	for i := range v.NumMethod() {
		name, m := v.Type().Method(i).Name, v.Method(i)
		if m.Type().NumIn() < 2 || m.Type().In(1) != reflect.TypeFor[admin.Actor]() {
			continue
		}
		checked++
		t.Run(name, func(t *testing.T) {
			in := []reflect.Value{reflect.ValueOf(ctx), reflect.ValueOf(admin.Actor{UserID: owner})}
			for j := 2; j < m.Type().NumIn(); j++ {
				switch {
				case args[name] != nil:
					in = append(in, reflect.ValueOf(args[name][j-2]))
				case m.Type().In(j) == reflect.TypeFor[uuid.UUID]():
					in = append(in, reflect.ValueOf(org))
				default:
					in = append(in, reflect.Zero(m.Type().In(j)))
				}
			}
			out := m.Call(in)
			if err, _ := out[len(out)-1].Interface().(error); !errors.Is(err, admin.ErrForbidden) {
				t.Errorf("error = %v, want ErrForbidden", err)
			}
		})
	}
	if checked < 30 {
		t.Errorf("only %d operations found", checked)
	}
	var rows int
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM audit_log`).Scan(&rows); err != nil || rows != 0 {
		t.Errorf("audit rows = %d, err %v, want none", rows, err)
	}
}
