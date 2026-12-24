# Runbook: Telegram bot

An installation can have one Telegram bot. With it, people acknowledge incidents and see open incidents in Telegram. The bot is off until the platform admin sets it. Without it Proreta makes no request to Telegram for this feature.

A person works with the bot in two places:

- **A linked group** gets the alerts of its events. The messages about an open incident have an **Acknowledge** button.
- **A private chat** with the bot answers commands. Only the person reads it.

The older [Telegram channel](alerts-telegram.md) with a bot of your own stays as it is. It has no button.

> **A message is not a call.** A Telegram message does not make a sound on a phone that is muted, in a "do not disturb" mode or without a network. Do not make Telegram your only way to reach a person at night.
>
> **Proreta cannot report that Proreta is down.** Watch the installation from outside, see [self-monitoring](self-monitoring.md).

## Set the bot (platform admin)
1. In Telegram, open a chat with `@BotFather`, send `/newbot` and follow its questions. It returns the **bot token**.
2. Leave the privacy mode of the bot on (the default). The bot then does not receive the talk in a group.
3. In Proreta, open **Admin → Telegram bot**, enter the token and save it. Proreta asks Telegram which bot it is and shows its name.
4. Link your own Telegram account in your profile, then press **Test**. The bot sends you a message.

**Two installations must not share one bot.** Telegram gives each message to one reader, so each installation would lose a part of the button presses. This includes a test installation, a restored copy of the database and a developer's computer. Make one bot for each installation. The admin page shows `conflict` when it sees another reader.

The bot must not have a webhook. Do not use a bot that another program already uses.

### Network
The `api` process and the `jobs` process need outgoing access to `https://api.telegram.org`, port 443. Nothing connects to Proreta: the bot asks Telegram for new messages, so the installation needs no public address. The client is the guarded client of the other channels: it uses no proxy from the environment and follows no redirects.

### Replace or remove the bot
- **A new token of the same bot** (after `/revoke`): enter it. All links stay.
- **Another bot**: every linked group becomes `failed`, and every linked account becomes inactive. People link them again. If you set the earlier bot again, its links work again.
- **Remove**: Proreta erases the token. The links behave as with another bot.

If the token leaks, send `/revoke` to `@BotFather` at once and store the new token. A person with the token can read the messages that people send to the bot and can write as the bot.

## Link your account
1. Open your profile in Proreta, section **Telegram**, and press **Link Telegram**.
2. Open the link and press **Start** in Telegram.

The code in the link works once, for 10 minutes. Do not give it to another person: the Telegram account that uses it acts as you. The link belongs to your user, so it works for all your organizations. A Telegram account belongs to one user at a time: a new link replaces the earlier one. Remove the link in the same section.

## Link a group
You need the permission `channel.manage` ([Roles and permissions](../roles.md)) and a linked account.

1. Open **Settings → Notification channels** and press **Link a Telegram group**. Choose a project, or the whole organization, and press **Make a code**.
2. Open the link and choose the group. If the bot is already in the group, send the shown `/link` command in the group instead.

The group is now a channel. Choose its events and reminders as for the other channels. Only you can use your code. If you write in the group as an anonymous administrator, the bot cannot see who you are and refuses the code.

**Everybody in the group reads the messages**, also a person without an account in Proreta. Proreta never sends a restricted incident or a security incident to a linked group, and this cannot be turned on.

## Acknowledge from Telegram
Press **Acknowledge** under a message. The bot checks each press again: your account, your membership in the organization, your role and the incident. The rights are those of the web app. A person who left the organization, or whose account is disabled, loses the bot at once. To be in the group gives no rights.

After an acknowledge from any place, the group gets a message with the name of the person, and the button disappears from the earlier messages. The button also disappears when the incident ends. A press on an old button changes nothing.

## Commands
| Command | Where | What it does |
|---|---|---|
| `/incidents` | Private chat | Lists up to 10 open incidents of your organizations. It does not list restricted and security incidents, and says how many there are |
| `/link <code>` | Group | Links the group |
| `/help` | Private chat | Shows the commands |

## Delivery
Messages to linked groups use the queue, the retries and the results of the [Telegram channels](alerts-telegram.md#delivery-retries-and-failures). The differences are:

- All organizations share the limits of one bot. The organizations take turns, so one busy organization does not delay the others.
- One group gets at most one message each 3 seconds.
- A `429` answer delays only the message that got it.

When the bot is removed from a group, the channel becomes `failed`. Add the bot again, edit the channel and press **Link again or to another group**.

## How the bot reads
One `api` process reads at a time. The others wait and take over within about 90 seconds if it stops without a warning. After a restart Proreta reads the messages again that it did not finish, so no press is lost. Telegram keeps unread messages for 24 hours.

An update that fails three times is skipped and logged without its text. The person gets an answer that nothing may have changed.

One Telegram account can send 30 commands or presses in a minute. After 5 wrong codes it waits 15 minutes.

## Audit
| Action | When |
|---|---|
| `admin.telegram_bot.updated`, `admin.telegram_bot.removed` | The platform admin sets or removes the bot |
| `account.telegram_linked`, `account.telegram_unlinked` | A user links or unlinks an account |
| `channel.created`, `channel.updated` | A group is linked |

What a person does through the bot is recorded as their own action, with `via: telegram`. The token and the codes are never recorded.

## Upgrade
Link groups after the rollout is complete. An `api` or `jobs` process of the previous version ignores linked groups, so their messages wait for a new `jobs` process and are not lost.

## Troubleshooting
| Symptom | Check |
|---|---|
| The admin page shows `conflict` | Another program or another installation reads the same bot, or the bot has a webhook. Make a new bot, or stop the other reader |
| The admin page shows `bad_token` | The token was revoked. Enter the new one |
| The admin page shows `connect`, `dns` or `timeout` | The `api` process cannot reach `api.telegram.org` |
| The bot does not answer | Look at "last read" on the admin page. If it is older than a few minutes, look at the log of `api` for `telegram` |
| "Your Telegram account is not linked" | Link it in your profile. After another bot was set, link it again |
| "This code is wrong, used or expired" | Make a new code. A group code works only for the person who made it |
| A button does not disappear | Telegram did not accept the change. The button does nothing harmful: a press says that the incident is already acknowledged |
| The channel of a group is `failed` | The bot was removed from the group or replaced. Edit the channel and link it again |
