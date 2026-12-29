package api

import (
	"context"
	"strconv"

	"github.com/proreta-io/proreta/backend/internal/admin"
	"github.com/proreta-io/proreta/backend/internal/api/gen"
	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/platform/httpx"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
	"github.com/proreta-io/proreta/backend/internal/telegram"
)

// The token of the Telegram bot is write-only: no handler returns it, and a failure of the Bot API reaches
// the client only as a kind (errors.go).

func toAdminTelegramBot(b *admin.TelegramBot) gen.AdminTelegramBot {
	if b == nil {
		return gen.AdminTelegramBot{}
	}
	id := strconv.FormatInt(b.ID, 10)
	return gen.AdminTelegramBot{Configured: true, Username: &b.Username, BotId: &id, LastReadAt: b.LastReadAt, Error: b.Error, UpdatedAt: &b.UpdatedAt}
}

func (s *server) AdminGetTelegramBot(ctx context.Context, _ gen.AdminGetTelegramBotRequestObject) (gen.AdminGetTelegramBotResponseObject, error) {
	a, err := s.adminActor(ctx)
	if err != nil {
		return nil, err
	}
	b, err := s.admin.TelegramBot(ctx, a)
	if err != nil {
		return nil, err
	}
	return gen.AdminGetTelegramBot200JSONResponse(toAdminTelegramBot(b)), nil
}

func (s *server) AdminSetTelegramBot(ctx context.Context, req gen.AdminSetTelegramBotRequestObject) (gen.AdminSetTelegramBotResponseObject, error) {
	a, err := s.adminActor(ctx)
	if err != nil {
		return nil, err
	}
	b, err := s.admin.SetTelegramBot(ctx, a, req.Body.Token)
	if err != nil {
		return nil, err
	}
	return gen.AdminSetTelegramBot200JSONResponse(toAdminTelegramBot(b)), nil
}

func (s *server) AdminDeleteTelegramBot(ctx context.Context, _ gen.AdminDeleteTelegramBotRequestObject) (gen.AdminDeleteTelegramBotResponseObject, error) {
	a, err := s.adminActor(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.admin.DeleteTelegramBot(ctx, a); err != nil {
		return nil, err
	}
	return gen.AdminDeleteTelegramBot204Response{}, nil
}

func (s *server) AdminTestTelegramBot(ctx context.Context, _ gen.AdminTestTelegramBotRequestObject) (gen.AdminTestTelegramBotResponseObject, error) {
	a, err := s.adminActor(ctx)
	if err != nil {
		return nil, err
	}
	key := "telegram:" + a.UserID.String()
	if ok, wait := s.emailTestBurst.Reserve(key); !ok {
		return nil, &auth.RateLimitedError{RetryAfter: wait}
	}
	if ok, wait := s.emailTestHourly.Reserve(key); !ok {
		return nil, &auth.RateLimitedError{RetryAfter: wait}
	}
	link, err := s.telegram.Account(ctx, a.UserID)
	if err != nil {
		return nil, err
	}
	chat := ""
	if link.Active {
		chat = strconv.FormatInt(link.ChatID, 10)
	}
	name, err := s.admin.TestTelegramBot(ctx, a, chat)
	if err != nil {
		return nil, err
	}
	return gen.AdminTestTelegramBot200JSONResponse{Username: name, MessageSent: chat != ""}, nil
}

func (s *server) GetTelegramAccount(ctx context.Context, _ gen.GetTelegramAccountRequestObject) (gen.GetTelegramAccountResponseObject, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, err
	}
	a, err := s.telegram.Account(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	out := gen.GetTelegramAccount200JSONResponse{Linked: a.Linked, Active: a.Active}
	if a.BotUsername != "" {
		out.BotUsername = &a.BotUsername
	}
	if a.Linked {
		out.Name, out.LinkedAt = &a.Name, &a.LinkedAt
	}
	return out, nil
}

func (s *server) UnlinkTelegramAccount(ctx context.Context, _ gen.UnlinkTelegramAccountRequestObject) (gen.UnlinkTelegramAccountResponseObject, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.telegram.Unlink(ctx, p, httpx.ClientIP(httpRequest(ctx), s.cfg.TrustedProxyHops)); err != nil {
		return nil, err
	}
	return gen.UnlinkTelegramAccount204Response{}, nil
}

func toTelegramCode(c telegram.Code) gen.TelegramCode {
	out := gen.TelegramCode{Url: c.URL, ExpiresAt: c.ExpiresAt}
	if c.Command != "" {
		out.Command = &c.Command
	}
	return out
}

func (s *server) CreateTelegramAccountCode(ctx context.Context, _ gen.CreateTelegramAccountCodeRequestObject) (gen.CreateTelegramAccountCodeResponseObject, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, err
	}
	c, err := s.telegram.NewAccountCode(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	return gen.CreateTelegramAccountCode201JSONResponse(toTelegramCode(c)), nil
}

func (s *server) CreateTelegramGroupCode(ctx context.Context, req gen.CreateTelegramGroupCodeRequestObject) (gen.CreateTelegramGroupCodeResponseObject, error) {
	a, err := s.notifyActor(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	wide := b.OrganizationWide != nil && *b.OrganizationWide
	if b.ChannelId != nil && (b.ProjectId != nil || wide) || b.ProjectId != nil && wide {
		return nil, &validation.Error{Fields: []validation.FieldError{{Field: "projectId", Message: "choose a channel, a project or the whole organization"}}}
	}
	c, err := s.telegram.NewGroupCode(ctx, a, telegram.GroupTarget{ChannelID: b.ChannelId, ProjectID: b.ProjectId, OrganizationWide: wide})
	if err != nil {
		return nil, err
	}
	return gen.CreateTelegramGroupCode201JSONResponse(toTelegramCode(c)), nil
}
