package incidents

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/incidents/incidentsdb"
	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/platform/uuidv7"
	"github.com/proreta-io/proreta/backend/internal/statuspages"
)

// notifyChange queues the notification of a lifecycle step of a manual or security incident (an
// event of notify: opened, updated, resolved) to the subscribed channels of its project, in the
// caller's transaction. Automatic incidents notify through their monitor and are skipped. A
// restricted incident goes only to channels marked allow_restricted, so the others do not learn it
// exists. Only public text is ever sent: body is "" for internal entries.
func (m *Manager) notifyChange(ctx context.Context, q *incidentsdb.Queries, a Actor, in Incident, event, body string) error {
	return m.notifyChannels(ctx, q, a, in, event, body, "", nil)
}

// notifyAcknowledged queues, in the caller's transaction, the message that by acknowledged the
// incident. An automatic incident tells the channels that got its alert; a manual or security one
// tells the channels that get its updates. A merged incident stays quiet.
func (m *Manager) notifyAcknowledged(ctx context.Context, q *incidentsdb.Queries, a Actor, in Incident, by string) error {
	if in.MergedIntoID != nil {
		return nil
	}
	if !in.Automatic() {
		return m.notifyChannels(ctx, q, a, in, notify.EventIncidentUpdated, "", by, nil)
	}
	rows, err := q.ListAcknowledgedDeliveries(ctx, incidentsdb.ListAcknowledgedDeliveriesParams{TenantID: a.TenantID, IncidentID: &in.ID, AcknowledgedBy: by})
	if err != nil {
		return fmt.Errorf("incidents: acknowledged channels: %w", err)
	}
	for _, r := range rows {
		if err := q.InsertDelivery(ctx, incidentsdb.InsertDeliveryParams{ID: uuidv7.New(), TenantID: a.TenantID, Kind: notify.DeliveryAcknowledged,
			MonitorID: r.MonitorID, SpeculaID: r.SpeculaID, IncidentID: &in.ID, ChannelID: r.ChannelID, Payload: r.Payload}); err != nil {
			return fmt.Errorf("incidents: queue acknowledged: %w", err)
		}
	}
	return nil
}

// notifyChannels is notifyChange; only limits it to the channels of one project (the project an
// organization incident was just linked to), and acknowledgedBy makes it say who acknowledged.
func (m *Manager) notifyChannels(ctx context.Context, q *incidentsdb.Queries, a Actor, in Incident, event, body, acknowledgedBy string, only *uuid.UUID) error {
	if in.Automatic() || in.Number == nil {
		return nil
	}
	channels, err := q.IncidentChannels(ctx, incidentsdb.IncidentChannelsParams{TenantID: a.TenantID, ProjectID: in.ProjectID, IncidentID: in.ID, OnlyProject: only, Event: event})
	if err != nil {
		return fmt.Errorf("incidents: channels: %w", err)
	}
	channels = slices.DeleteFunc(channels, func(c incidentsdb.IncidentChannelsRow) bool {
		// A linked Telegram group is a room of people the organization does not control.
		return in.Visibility == VisibilityRestricted && !c.AllowRestricted || in.Source == SourceSecurity && c.Type == notify.TypeTelegramBot
	})
	if len(channels) == 0 {
		return nil
	}
	names, err := q.NotificationNames(ctx, incidentsdb.NotificationNamesParams{TenantID: a.TenantID, ProjectID: in.ProjectID})
	if err != nil {
		return fmt.Errorf("incidents: names: %w", err)
	}
	id, started := in.ID, in.StartedAt
	raw, err := json.Marshal(notify.Payload{IncidentID: &id, StartedAt: &started, ResolvedAt: in.ResolvedAt, IncidentNumber: *in.Number, IncidentNumberKind: in.NumberKind,
		Title: in.Title, Severity: in.Severity, Status: in.Status, Body: truncateRunes(body, notify.MaxUpdateBody), AcknowledgedBy: acknowledgedBy,
		ProjectName: names.ProjectName, OrganizationName: names.OrganizationName})
	if err != nil {
		return fmt.Errorf("incidents: payload: %w", err)
	}
	for _, c := range channels {
		if err := q.InsertIncidentDelivery(ctx, incidentsdb.InsertIncidentDeliveryParams{ID: uuidv7.New(), TenantID: a.TenantID,
			Kind: event, IncidentID: &id, ChannelID: c.ID, Payload: raw}); err != nil {
			return fmt.Errorf("incidents: queue notification: %w", err)
		}
	}
	return nil
}

// refreshPages rebuilds, in the caller's transaction, the snapshot of every status page the
// incident is published on, and of the extra pages (one it was just taken off), so the public page
// changes with the next request instead of the next periodic rebuild.
func (m *Manager) refreshPages(ctx context.Context, q *incidentsdb.Queries, tx pgx.Tx, a Actor, id uuid.UUID, extra ...uuid.UUID) error {
	pages, err := q.ListIncidentPages(ctx, incidentsdb.ListIncidentPagesParams{TenantID: a.TenantID, IncidentID: id})
	if err != nil {
		return fmt.Errorf("incidents: pages: %w", err)
	}
	for _, p := range append(pages, extra...) {
		if _, err := statuspages.Refresh(ctx, tx, a.TenantID, p, m.now()); err != nil {
			return err
		}
	}
	return nil
}

// IncidentDeliveryRouted reports whether a queued incident notification may still go to its
// channel: the channel still belongs to the incident's project. tx is a tenant transaction (jobs).
func IncidentDeliveryRouted(ctx context.Context, tx pgx.Tx, tenantID, incidentID, channelID uuid.UUID) (bool, error) {
	ok, err := incidentsdb.New(tx).IncidentDeliveryRouted(ctx, incidentsdb.IncidentDeliveryRoutedParams{ChannelID: channelID, TenantID: tenantID, IncidentID: incidentID})
	if err != nil {
		return false, fmt.Errorf("incidents: delivery route: %w", err)
	}
	return ok, nil
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n]) + "…"
}
