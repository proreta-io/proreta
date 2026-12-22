package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// TelegramHost is the only host a Telegram channel sends to.
const TelegramHost = "api.telegram.org"

// maxTelegramAnswer bounds how much of an answer is read: a success returns the sent message.
const maxTelegramAnswer = 64 << 10

var (
	// The token becomes a path segment of the request URL, so it must not carry a separator.
	botTokenPattern = regexp.MustCompile(`^[0-9]{1,20}:[A-Za-z0-9_-]{20,100}$`)
	// Chat ids have at most 52 significant bits (16 digits).
	chatIDPattern = regexp.MustCompile(`^(-?[1-9][0-9]{0,15}|@[A-Za-z][A-Za-z0-9_]{3,31})$`)
)

// ValidateBotToken returns a message for the user when token is not a bot token, or "". The message
// never repeats the value.
func ValidateBotToken(token string) string {
	if token == "" {
		return "is required"
	}
	if !botTokenPattern.MatchString(token) {
		return "must be a bot token from @BotFather, such as 123456:ABC-DEF..."
	}
	return ""
}

// ValidateChatID returns a message for the user when id is not a chat a bot can send to, or "".
func ValidateChatID(id string) string {
	if id == "" {
		return "is required"
	}
	if !chatIDPattern.MatchString(id) {
		return "must be a numeric chat id, such as -1001234567890, or @channelname"
	}
	return ""
}

// TelegramNotifier sends messages with the sendMessage method of the Telegram Bot API.
type TelegramNotifier struct {
	client Doer
	now    func() time.Time
}

// NewTelegramNotifier returns a notifier sending through client (NewSlackClient in production).
func NewTelegramNotifier(client Doer) *TelegramNotifier {
	return &TelegramNotifier{client: client, now: time.Now}
}

// Send posts text (Telegram HTML) to a chat. The token and the chat id are validated again before
// every send. Every failure is a *SendError, which never carries the request URL (it holds the token)
// or Telegram's description.
func (n *TelegramNotifier) Send(ctx context.Context, token, chatID, text string) error {
	if ValidateBotToken(token) != "" {
		return &SendError{Kind: KindBadToken, Permanent: true, Telegram: true}
	}
	if ValidateChatID(chatID) != "" {
		return &SendError{Kind: KindChatNotFound, Permanent: true, Telegram: true}
	}
	movedTo, err := n.sendMessage(ctx, token, chatID, text)
	if movedTo != 0 {
		// shortcut: a group that became a supergroup costs two calls per message until somebody
		// stores its new id; store it here if that matters.
		_, err = n.sendMessage(ctx, token, strconv.FormatInt(movedTo, 10), text)
	}
	if err != nil {
		return err
	}
	return nil
}

// sendMessage makes one call. movedTo is the new id of a group that became a supergroup, else 0.
func (n *TelegramNotifier) sendMessage(ctx context.Context, token, chatID, text string) (movedTo int64, _ error) {
	body, err := json.Marshal(map[string]any{
		"chat_id": chatID, "text": text, "parse_mode": "HTML",
		"link_preview_options": map[string]bool{"is_disabled": true},
	})
	if err != nil {
		return 0, &SendError{Kind: KindOther, Telegram: true}
	}
	status, header, raw, serr := roundTrip(ctx, n.client, "https://"+TelegramHost+"/bot"+token+"/sendMessage", "application/json", body, maxTelegramAnswer)
	if serr != nil {
		serr.Telegram = true
		return 0, serr
	}
	var answer struct {
		OK          bool   `json:"ok"`
		ErrorCode   int    `json:"error_code"`
		Description string `json:"description"`
		Parameters  struct {
			RetryAfter      int   `json:"retry_after"`
			MigrateToChatID int64 `json:"migrate_to_chat_id"`
		} `json:"parameters"`
	}
	success := status >= 200 && status <= 299
	if json.Unmarshal(raw, &answer) != nil {
		if success {
			return 0, nil
		}
		// Not an answer of the Bot API (a proxy or an outage page): never permanent.
		if status == http.StatusTooManyRequests {
			return 0, &SendError{Kind: KindRateLimited, Status: status, Telegram: true, RetryAfter: parseRetryAfter(header.Get("Retry-After"), n.now())}
		}
		return 0, &SendError{Kind: KindHTTPStatus, Status: status, Telegram: true}
	}
	if success && answer.OK {
		return 0, nil
	}
	code := status
	if success {
		code = answer.ErrorCode
	}
	e := &SendError{Kind: KindHTTPStatus, Status: code, Telegram: true}
	switch {
	case code == http.StatusTooManyRequests:
		e.Kind = KindRateLimited
		e.RetryAfter = parseRetryAfter(strconv.Itoa(answer.Parameters.RetryAfter), n.now())
	case answer.Parameters.MigrateToChatID != 0:
		return answer.Parameters.MigrateToChatID, e
	case code == http.StatusUnauthorized, code == http.StatusNotFound:
		e.Kind, e.Permanent = KindBadToken, true
	case code == http.StatusForbidden:
		e.Kind, e.Permanent = KindBotBlocked, true
	case code == http.StatusBadRequest && strings.Contains(strings.ToLower(answer.Description), "chat not found"):
		// Any other 400 is retried like a server error and leaves the channel active.
		e.Kind, e.Permanent = KindChatNotFound, true
	}
	return 0, e
}
