import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { AdminTelegramBot, Channel, TelegramAccount, TelegramCode } from "../api/endpoints";
import { json, mockApi, problem, renderApp, session, signedIn } from "../test/utils";

const asAdmin = {
  "GET /api/v1/auth/me": () =>
    json({ ...session, user: { ...session.user, isPlatformAdmin: true } }),
};

const bot = (over: Partial<AdminTelegramBot> = {}): AdminTelegramBot => ({
  configured: true,
  username: "acme_bot",
  botId: "7001",
  lastReadAt: "2026-12-24T09:00:00Z",
  error: null,
  updatedAt: "2026-12-24T08:00:00Z",
  ...over,
});
const noBot = bot({
  configured: false,
  username: null,
  botId: null,
  lastReadAt: null,
  updatedAt: null,
});

const account = (over: Partial<TelegramAccount> = {}): TelegramAccount => ({
  botUsername: "acme_bot",
  linked: true,
  active: true,
  name: "Olena K",
  linkedAt: "2026-12-24T08:00:00Z",
  ...over,
});
const unlinked = account({ linked: false, active: false, name: null, linkedAt: null });

const code = (over: Partial<TelegramCode> = {}): TelegramCode => ({
  url: "https://t.me/acme_bot?start=CODE",
  command: null,
  expiresAt: "2030-01-01T00:00:00Z",
  ...over,
});

const group = (over: Partial<Channel> = {}): Channel => ({
  id: "c1",
  projectId: "p1",
  name: "Ops",
  type: "telegram_bot",
  chatId: "-1001",
  configHidden: false,
  allowRestricted: false,
  events: ["down"],
  mention: [],
  reminderMinutes: 0,
  status: "active",
  createdAt: "2026-12-24T08:00:00Z",
  updatedAt: "2026-12-24T08:00:00Z",
  ...over,
});

const profile = {
  ...signedIn,
  "GET /api/v1/auth/identities": () =>
    json({ items: [], passwordSet: true, passwordLoginEnabled: true }),
  "GET /api/v1/auth/api-tokens": () => json({ items: [] }),
};

describe("admin Telegram bot page", () => {
  it("is only for the platform admin", async () => {
    mockApi(signedIn);
    renderApp("/admin/telegram");
    expect(await screen.findByText(/not found/i)).toBeInTheDocument();
  });

  it("stores a token, tests the bot and removes it", async () => {
    let current = noBot;
    let sent: unknown;
    mockApi({
      ...asAdmin,
      "GET /api/v1/admin/telegram-bot": () => json(current),
      "PUT /api/v1/admin/telegram-bot": async (req) => {
        sent = await req.json();
        current = bot();
        return json(current);
      },
      "POST /api/v1/admin/telegram-bot/test": () =>
        json({ username: "acme_bot", messageSent: false }),
      "DELETE /api/v1/admin/telegram-bot": () => {
        current = noBot;
        return new Response(null, { status: 204 });
      },
    });
    renderApp("/admin/telegram");
    expect(await screen.findByRole("heading", { name: "No bot is set" })).toBeInTheDocument();
    const token = screen.getByLabelText("Bot token");
    expect(token).toHaveClass("secret-text");
    await userEvent.type(token, "7001:TESTsecretTESTsecretTEST");
    await userEvent.click(screen.getByRole("button", { name: "Save bot" }));
    expect(await screen.findByRole("heading", { name: "@acme_bot" })).toBeInTheDocument();
    expect(sent).toEqual({ token: "7001:TESTsecretTESTsecretTEST" });
    expect(screen.queryByLabelText(/bot token/i)).not.toBeInTheDocument();
    expect(document.body.innerHTML).not.toContain("TESTsecret");

    await userEvent.click(screen.getByRole("button", { name: "Test" }));
    expect(await screen.findByText(/link your own account in your profile/)).toBeInTheDocument();

    await userEvent.click(screen.getByRole("button", { name: "Remove bot" }));
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent("Every linked group stops getting alerts");
    await userEvent.click(within(dialog).getByRole("button", { name: "Remove bot" }));
    expect(await screen.findByRole("heading", { name: "No bot is set" })).toBeInTheDocument();
  });

  it("shows a refused token at its field and explains a second reader", async () => {
    mockApi({
      ...asAdmin,
      "GET /api/v1/admin/telegram-bot": () => json(bot({ error: "conflict" })),
      "PUT /api/v1/admin/telegram-bot": () =>
        problem(422, "Validation failed", {
          fieldErrors: [{ field: "token", message: "Telegram does not know this token" }],
        }),
    });
    renderApp("/admin/telegram");
    expect(await screen.findByText(/Two installations must not share one bot/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Replace" }));
    await userEvent.type(screen.getByLabelText("New bot token"), "x");
    await userEvent.click(screen.getByRole("button", { name: "Save bot" }));
    expect(await screen.findByText("Telegram does not know this token")).toBeInTheDocument();
  });
});

describe("Telegram account in the profile", () => {
  it("is not there without a bot", async () => {
    mockApi({
      ...profile,
      "GET /api/v1/telegram/account": () => json({ ...unlinked, botUsername: null }),
    });
    renderApp("/profile");
    expect(await screen.findByRole("heading", { name: "API tokens" })).toBeInTheDocument();
    await waitFor(() =>
      expect(screen.queryByRole("heading", { name: "Telegram" })).not.toBeInTheDocument(),
    );
  });

  it("links with a one-time link, notices the link and unlinks", async () => {
    let current = unlinked;
    mockApi({
      ...profile,
      "GET /api/v1/telegram/account": () => json(current),
      "POST /api/v1/telegram/account/codes": () => {
        current = account();
        return json(code(), 201);
      },
      "DELETE /api/v1/telegram/account": () => {
        current = unlinked;
        return new Response(null, { status: 204 });
      },
    });
    const tab = { opener: window, location: { href: "" }, close: vi.fn() };
    const open = vi.spyOn(window, "open").mockReturnValue(tab as unknown as Window);
    renderApp("/profile");
    await userEvent.click(await screen.findByRole("button", { name: "Connect Telegram" }));
    expect(open).toHaveBeenCalledOnce();
    await waitFor(() => expect(tab.location.href).toBe("https://t.me/acme_bot?start=CODE"));
    expect(tab.opener).toBeNull();
    const link = await screen.findByRole("link", { name: "Open Telegram" });
    expect(link).toHaveAttribute("href", "https://t.me/acme_bot?start=CODE");
    expect(link).toHaveAttribute("target", "_blank");
    expect(await screen.findByText("Olena K", {}, { timeout: 5000 })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Open Telegram" })).not.toBeInTheDocument();

    await userEvent.click(screen.getByRole("button", { name: "Disconnect Telegram" }));
    await userEvent.click(
      within(screen.getByRole("dialog")).getByRole("button", { name: "Disconnect" }),
    );
    expect(await screen.findByRole("button", { name: "Connect Telegram" })).toBeInTheDocument();
  });

  it("says when the link belongs to an earlier bot", async () => {
    mockApi({
      ...profile,
      "GET /api/v1/telegram/account": () => json(account({ active: false })),
    });
    renderApp("/profile");
    expect(await screen.findByText(/set another bot/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Connect again" })).toBeInTheDocument();
  });
});

describe("Telegram group channel", () => {
  it("offers no group without a bot", async () => {
    mockApi({
      ...signedIn,
      "GET /api/v1/channels": () => json({ items: [] }),
      "GET /api/v1/telegram/account": () => json({ ...unlinked, botUsername: null }),
    });
    renderApp("/channels");
    expect(await screen.findByRole("button", { name: "Add channel" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Link a Telegram group" })).not.toBeInTheDocument();
  });

  it("asks for the own account first", async () => {
    mockApi({
      ...signedIn,
      "GET /api/v1/channels": () => json({ items: [] }),
      "GET /api/v1/telegram/account": () => json(unlinked),
    });
    renderApp("/channels");
    await userEvent.click(await screen.findByRole("button", { name: "Link a Telegram group" }));
    expect(screen.getByRole("link", { name: "profile" })).toHaveAttribute(
      "href",
      "/profile#telegram-heading",
    );
    expect(screen.queryByRole("button", { name: "Make a code" })).not.toBeInTheDocument();
  });

  it("makes a code, waits for the group, and edits the channel without a secret", async () => {
    let items: Channel[] = [];
    const sent: unknown[] = [];
    mockApi({
      ...signedIn,
      "GET /api/v1/channels": () => json({ items }),
      "GET /api/v1/telegram/account": () => json(account()),
      "POST /api/v1/telegram/group-codes": async (req) => {
        sent.push(await req.json());
        return json(
          code({ url: "https://t.me/acme_bot?startgroup=CODE", command: "/link@acme_bot CODE" }),
          201,
        );
      },
      "PATCH /api/v1/channels/c1": async (req) => {
        sent.push(await req.json());
        return json(group());
      },
    });
    renderApp("/channels");
    await userEvent.click(await screen.findByRole("button", { name: "Link a Telegram group" }));
    await userEvent.click(screen.getByRole("button", { name: "Make a code" }));
    expect(
      await screen.findByRole("link", { name: "Choose the group in Telegram" }),
    ).toHaveAttribute("href", "https://t.me/acme_bot?startgroup=CODE");
    expect(screen.getByDisplayValue("/link@acme_bot CODE")).toBeInTheDocument();
    items = [group()];
    expect(
      await screen.findByText("Telegram group Ops linked", {}, { timeout: 5000 }),
    ).toBeInTheDocument();
    expect(sent).toEqual([{}]);
    expect(screen.getByRole("row", { name: /Ops/ })).toHaveTextContent("Telegram group");

    await userEvent.click(screen.getByRole("button", { name: "Edit Ops" }));
    expect(screen.queryByText("Configured, hidden")).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/restricted security incidents/)).not.toBeInTheDocument();
    await userEvent.click(screen.getByLabelText("Recovered"));
    await userEvent.click(screen.getByRole("button", { name: "Save channel" }));
    await waitFor(() => expect(sent).toHaveLength(2));
    expect(sent[1]).toEqual({ name: "Ops", events: ["down", "recovered"], reminderMinutes: 0 });

    await userEvent.click(await screen.findByRole("button", { name: "Edit Ops" }));
    await userEvent.click(screen.getByRole("button", { name: "Link again or to another group" }));
    await userEvent.click(screen.getByRole("button", { name: "Make a code" }));
    await waitFor(() => expect(sent[2]).toEqual({ channelId: "c1" }));
  });
});
