# Runbook: Telegram alert channels

A Telegram channel sends the alerts of its events to one Telegram chat: a group, a channel or a private chat. A bot of yours writes the messages. The text is fixed and equals the Slack text. Mentions are not supported.

Owners and maintainers of a project (or of the organization, for an organization-wide channel) create channels under **Settings → Notification channels → Add channel → Telegram**. The permission is the same as for Slack channels (`channel.manage`, see [Roles and permissions](../roles.md)).

This page is about channels with a bot of your own. The platform admin can also set one [Telegram bot for the installation](telegram-bot.md). You link a group to it without a token or a chat ID, and its messages have an **Acknowledge** button.

## Set up a channel
1. In Telegram, open a chat with `@BotFather` and send `/newbot`. Follow its questions. It returns the **bot token**, for example `123456:ABC-DEF...`.
2. Add the bot to the group. For a channel, add the bot as an administrator that may post messages. For a private chat, open the bot and press **Start**.
3. Find the **chat ID**. A public channel or public group can use its `@name` instead, and you can skip this step. For every other chat, call the Bot API method `getUpdates` on your own computer. The answer contains the chat ID as `chat.id`:

   ```sh
   read -rs BOT_TOKEN   # paste the token and press Enter; it stays out of the shell history
   printf 'url = "https://api.telegram.org/bot%s/getUpdates"\n' "$BOT_TOKEN" | curl -s -K -
   ```

   A group ID starts with a minus sign, for example `-1001234567890`. If `result` is empty, remove the bot, add it again and repeat the call. The method does not work for a bot that has a webhook.
4. In Proreta, enter the bot token and the chat ID, and save the channel.
5. Press **Test** on the saved channel. The test message must arrive in the chat.

Use a bot that only Proreta uses. Everybody who has the token can send messages as the bot.

## What is sent
The events, the reminders, the message about an acknowledge and the choice of channels are the same as for the other channel types ([Which channels get an alert](alerts-webhook.md#which-channels-get-an-alert)). Example:

```
🔴 API is down
https://api.example.com/health
Reason: timeout
Since: 2026-10-20 06:05:07 UTC
Open in Proreta
```

- Proreta escapes names, titles, URLs and update texts, so they cannot add formatting or hidden links. Telegram itself still turns a plain URL or `@name` in the text into a link.
- The monitor URL has no query string and no fragment, because they often carry tokens.
- Telegram accepts at most 4096 characters in one message. Proreta cuts a long public update at 3000 characters and a long monitor URL at 1000 characters, and ends the cut text with `…`. The link opens the full text.
- Link previews are off.

## The bot token
- The token is stored encrypted with the installation's keys, like a Slack webhook URL. The app and the API never show it again. Replace it by typing a new one.
- The token is part of the request URL of the Bot API. Proreta does not write this URL or the token to logs, audit entries, error messages or the stored delivery result.
- The chat ID is not a secret. The app shows it to the people who can see the settings of the channel.
- If the token leaks, send `/revoke` to `@BotFather` and store the new token.

## Network
Proreta sends to `https://api.telegram.org` only, through the same guarded client as for the other channels. The client uses no proxy from the environment, follows no redirects and waits at most 10 seconds for one request. The `api` process (test messages) and the `jobs` process (alerts) need access to this host.

## Delivery, retries and failures
Telegram deliveries use the same queue and the same retry rules as the other channels ([Delivery, retries and failures](alerts-webhook.md#delivery-retries-and-failures)). The differences are:

| Answer of Telegram | What Proreta does | `last_error` |
|---|---|---|
| `429` | Waits for `retry_after` of the answer, between 1 second and 10 minutes plus up to 25%. Without `retry_after` it waits 30 seconds. No attempt is used up, and the other messages of the channel wait too. Telegram limits a bot to about 20 messages per minute in one group | `rate_limited` |
| `401` or `404` | The token is not valid. The delivery and the channel become `failed` | `bad_token` |
| `400` "chat not found" | The delivery and the channel become `failed` | `chat_not_found` |
| `403` | The bot was blocked or removed, or it may not write. The delivery and the channel become `failed` | `bot_blocked` |
| A group became a supergroup | Sends the message to the new chat ID from the answer. Store the new ID in the channel, because each message needs two requests until then | none |
| Any other error | Up to 5 attempts. The channel stays `active` | `http_status` and the code |

Proreta sends nothing to a `failed` channel. Fix the cause, then edit the channel and save it. A new bot token or the chat ID (also the same one) makes the channel `active` again.

## Upgrade
During the rollout of the first version with Telegram channels, a `jobs` process of the previous version does not know the type. A delivery to a Telegram channel that such a process claims ends `failed` with `channel_missing`. Create the first Telegram channel after the rollout is complete.

## Troubleshooting
| Symptom | Check |
|---|---|
| Test fails with "does not know this bot token" | Copy the token from `@BotFather` again. `/revoke` makes the old token invalid |
| Test fails with "does not find this chat" | Check the chat ID, with its minus sign, and that the bot is in the chat. In a private chat, press **Start** first |
| Test fails with "may not write to this chat" | Add or unblock the bot. In a channel it must be an administrator that may post messages |
| Test fails with "refused the message (error 400)" | Usually the bot is in the chat, but it may not post there. Allow the members of the group to send messages, or make the bot an administrator. The channel stays `active`, because Telegram also uses this code for other errors |
| Test fails with "could not be reached" | The process cannot connect to `api.telegram.org`. The kind in brackets says why, for example `dns` or `connect` |
| Alerts arrive late in a busy group | Telegram rate-limits the bot (`rate_limited`). Use fewer events or a longer reminder interval |
