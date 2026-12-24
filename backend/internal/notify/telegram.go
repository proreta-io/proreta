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

const (
	// updateBatch updates of the largest size fit into maxTelegramUpdates.
	updateBatch        = 20
	maxTelegramUpdates = 4 << 20
	// maxPressAnswer is Telegram's limit for the answer to a button press.
	maxPressAnswer = 200
)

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

// TelegramNotifier calls the Telegram Bot API.
type TelegramNotifier struct {
	client Doer
	poll   Doer
	now    func() time.Time
}

// NewTelegramNotifier returns a notifier sending through client (NewSlackClient in production).
func NewTelegramNotifier(client Doer) *TelegramNotifier {
	return &TelegramNotifier{client: client, poll: client, now: time.Now}
}

// WithPoll sets the client of Updates (NewTelegramPollClient in production), which waits longer for
// an answer, and returns n.
func (n *TelegramNotifier) WithPoll(client Doer) *TelegramNotifier {
	n.poll = client
	return n
}

// Send posts text (Telegram HTML) to a chat. The token and the chat id are validated again before
// every send. Every failure is a *SendError, which never carries the request URL (it holds the token)
// or Telegram's description.
func (n *TelegramNotifier) Send(ctx context.Context, token, chatID, text string) error {
	_, err := n.SendMessage(ctx, token, TelegramText{ChatID: chatID, Text: text})
	return err
}

// TelegramButton is a button under a message: a press sends Data (at most 64 bytes) back to the bot.
type TelegramButton struct {
	Text string `json:"text"`
	Data string `json:"callback_data"`
}

// TelegramText is a message to send, in Telegram HTML.
type TelegramText struct {
	ChatID string
	Text   string
	// Buttons are the rows of buttons under the message.
	Buttons [][]TelegramButton
	// ReplyTo is the message this one answers, 0 for none. A deleted message is no error.
	ReplyTo int64
}

// SentMessage is where a message went.
type SentMessage struct {
	// ID is 0 when Telegram took the message but its answer was not readable.
	ID int64
	// ChatID differs from the one asked for after a group became a supergroup.
	ChatID string
}

// SendMessage is Send with buttons; it returns the id of the message (0 when Telegram accepted the
// message with an answer that cannot be read).
func (n *TelegramNotifier) SendMessage(ctx context.Context, token string, m TelegramText) (SentMessage, error) {
	if ValidateChatID(m.ChatID) != "" {
		return SentMessage{}, &SendError{Kind: KindChatNotFound, Permanent: true, Telegram: true}
	}
	params := map[string]any{
		"chat_id": m.ChatID, "text": m.Text, "parse_mode": "HTML",
		"link_preview_options": map[string]bool{"is_disabled": true},
	}
	if len(m.Buttons) > 0 {
		params["reply_markup"] = map[string]any{"inline_keyboard": m.Buttons}
	}
	if m.ReplyTo != 0 {
		params["reply_parameters"] = map[string]any{"message_id": m.ReplyTo, "allow_sending_without_reply": true}
	}
	var sent struct {
		MessageID int64 `json:"message_id"`
	}
	movedTo, err := n.call(ctx, token, "sendMessage", params, &sent)
	out := SentMessage{ChatID: m.ChatID}
	if movedTo != 0 {
		// A group that became a supergroup. Linked groups store the new id; a channel with its own bot
		// token pays two calls for each message.
		out.ChatID = strconv.FormatInt(movedTo, 10)
		params["chat_id"] = out.ChatID
		_, err = n.call(ctx, token, "sendMessage", params, &sent)
	}
	out.ID = sent.MessageID
	return out, err
}

// SetButtons replaces the buttons of a message the bot sent; none removes them.
func (n *TelegramNotifier) SetButtons(ctx context.Context, token, chatID string, messageID int64, buttons [][]TelegramButton) error {
	if buttons == nil {
		buttons = [][]TelegramButton{}
	}
	_, err := n.call(ctx, token, "editMessageReplyMarkup", map[string]any{
		"chat_id": chatID, "message_id": messageID, "reply_markup": map[string]any{"inline_keyboard": buttons},
	}, nil)
	return err
}

// AnswerPress ends the wait of the person who pressed a button and shows text to nobody else; alert
// makes it a dialog instead of a short notice.
func (n *TelegramNotifier) AnswerPress(ctx context.Context, token, pressID, text string, alert bool) error {
	_, err := n.call(ctx, token, "answerCallbackQuery", map[string]any{"callback_query_id": pressID, "text": cutUTF16(text, maxPressAnswer), "show_alert": alert}, nil)
	return err
}

// BotInfo is a bot as Telegram knows it.
type BotInfo struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

// BotInfo asks Telegram which bot the token belongs to.
func (n *TelegramNotifier) BotInfo(ctx context.Context, token string) (BotInfo, error) {
	var out BotInfo
	if _, err := n.call(ctx, token, "getMe", map[string]any{}, &out); err != nil {
		return BotInfo{}, err
	}
	if out.ID <= 0 || out.Username == "" {
		return BotInfo{}, &SendError{Kind: KindOther, Telegram: true}
	}
	return out, nil
}

// Updates waits up to wait for the updates from offset on. An offset confirms every earlier update.
func (n *TelegramNotifier) Updates(ctx context.Context, token string, offset int64, wait time.Duration) ([]json.RawMessage, error) {
	var out []json.RawMessage
	_, err := n.callWith(ctx, n.poll, wait+SendTimeout, maxTelegramUpdates, token, "getUpdates", map[string]any{
		"offset": offset, "limit": updateBatch, "timeout": int(wait / time.Second), "allowed_updates": []string{"message", "callback_query"},
	}, &out)
	return out, err
}

func (n *TelegramNotifier) call(ctx context.Context, token, method string, params, result any) (movedTo int64, _ error) {
	return n.callWith(ctx, n.client, SendTimeout, maxTelegramAnswer, token, method, params, result)
}

// callWith makes one call and decodes the result. Every failure is a *SendError without the request
// URL, the parameters or Telegram's description. movedTo is the new id of a group that became a
// supergroup, else 0.
func (n *TelegramNotifier) callWith(ctx context.Context, client Doer, timeout time.Duration, limit int64, token, method string, params, result any) (movedTo int64, _ error) {
	if ValidateBotToken(token) != "" {
		return 0, &SendError{Kind: KindBadToken, Permanent: true, Telegram: true}
	}
	body, err := json.Marshal(params)
	if err != nil {
		return 0, &SendError{Kind: KindOther, Telegram: true}
	}
	status, header, raw, serr := roundTripWithin(ctx, timeout, client, "https://"+TelegramHost+"/bot"+token+"/"+method, "application/json", body, limit)
	if serr != nil {
		serr.Telegram = true
		return 0, serr
	}
	var answer struct {
		OK          bool            `json:"ok"`
		Result      json.RawMessage `json:"result"`
		ErrorCode   int             `json:"error_code"`
		Description string          `json:"description"`
		Parameters  struct {
			RetryAfter      int   `json:"retry_after"`
			MigrateToChatID int64 `json:"migrate_to_chat_id"`
		} `json:"parameters"`
	}
	success := status >= 200 && status <= 299
	if json.Unmarshal(raw, &answer) != nil {
		if success && method == "sendMessage" {
			return 0, nil // sent; a retry would post it twice
		}
		// Not an answer of the Bot API (a proxy or an outage page): never permanent.
		if status == http.StatusTooManyRequests {
			return 0, &SendError{Kind: KindRateLimited, Status: status, Telegram: true, RetryAfter: parseRetryAfter(header.Get("Retry-After"), n.now())}
		}
		return 0, &SendError{Kind: KindHTTPStatus, Status: status, Telegram: true}
	}
	if success && answer.OK {
		if result != nil && json.Unmarshal(answer.Result, result) != nil && method != "sendMessage" {
			return 0, &SendError{Kind: KindOther, Telegram: true}
		}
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
	case code == http.StatusConflict:
		e.Kind = KindConflict
	case code == http.StatusBadRequest && strings.Contains(strings.ToLower(answer.Description), "chat not found"):
		// Any other 400 is retried like a server error and leaves the channel active.
		e.Kind, e.Permanent = KindChatNotFound, true
	}
	return 0, e
}
