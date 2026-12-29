import {
  emptyChannelForm,
  eventsLabel,
  ORGANIZATION_WIDE,
  reminderLabel,
  toChannelCreate,
  toChannelUpdate,
  validateChannelForm,
  type ChannelFormValues,
} from "./channels";

const valid: ChannelFormValues = {
  ...emptyChannelForm,
  name: " #ops ",
  webhookUrl: " https://hooks.slack.com/services/T0/B0/x ",
};

describe("channel form", () => {
  it("accepts a valid form and builds the bodies", () => {
    expect(validateChannelForm(valid, true)).toEqual({});
    expect(
      toChannelCreate({ ...valid, mention: " @here  <@U0ABC> @here", reminderMinutes: "15" }),
    ).toEqual({
      name: "#ops",
      webhookUrl: "https://hooks.slack.com/services/T0/B0/x",
      events: ["down", "recovered", "tls_expiring"],
      mention: ["@here", "<@U0ABC>"],
      reminderMinutes: 15,
      allowRestricted: false,
    });
    // Editing without a new URL keeps the stored webhook.
    const opened = { ...valid, webhookUrl: "", project: "p1" };
    expect(toChannelUpdate(opened, opened)).toEqual({});
    expect(toChannelUpdate(opened, { ...opened, reminderMinutes: "15" })).toEqual({
      reminderMinutes: 15,
    });
    // A move names only the new place.
    expect(toChannelUpdate(opened, { ...opened, project: ORGANIZATION_WIDE })).toEqual({
      organizationWide: true,
    });
    expect(toChannelUpdate({ ...opened, project: ORGANIZATION_WIDE }, opened)).toEqual({
      projectId: "p1",
    });
    expect(validateChannelForm({ ...valid, webhookUrl: "" }, false)).toEqual({});
    expect(validateChannelForm({ ...valid, webhookUrl: "" }, true)).toHaveProperty("webhookUrl");
  });

  it("rejects what the server would reject", () => {
    const errors = validateChannelForm(
      {
        ...emptyChannelForm,
        name: "",
        project: "",
        webhookUrl: "https://example.com/hook",
        events: [],
        mention: "@everyone",
        reminderMinutes: "4",
      },
      true,
    );
    expect(Object.keys(errors).sort()).toEqual([
      "events",
      "mention",
      "name",
      "reminderMinutes",
      "webhookUrl",
    ]);
    expect(
      validateChannelForm({ ...valid, mention: "@here @channel <@U1AB> <@U2AB>" }, true),
    ).toHaveProperty("mention");
    expect(validateChannelForm({ ...valid, mention: "<https://evil|x>" }, true)).toHaveProperty(
      "mention",
    );
    expect(validateChannelForm({ ...valid, reminderMinutes: "1441" }, true)).toHaveProperty(
      "reminderMinutes",
    );
    expect(validateChannelForm({ ...valid, reminderMinutes: "" }, true)).toEqual({});
    expect(validateChannelForm({ ...valid, name: "x".repeat(61) }, true)).toHaveProperty("name");
  });

  it("handles a Telegram channel", () => {
    const telegram: ChannelFormValues = {
      ...emptyChannelForm,
      type: "telegram",
      name: "ops",
      botToken: " 123456:TESTsecretTESTsecret ",
      chatId: " -1001234567890 ",
      // Left over from another type: not checked and not sent.
      webhookUrl: "nonsense",
      mention: "@everyone",
    };
    expect(validateChannelForm(telegram, true)).toEqual({});
    expect(toChannelCreate(telegram)).toEqual({
      type: "telegram",
      name: "ops",
      botToken: "123456:TESTsecretTESTsecret",
      chatId: "-1001234567890",
      events: ["down", "recovered", "tls_expiring"],
      reminderMinutes: 0,
      allowRestricted: false,
    });
    expect(validateChannelForm({ ...telegram, chatId: "@ops_alerts" }, true)).toEqual({});
    expect(
      Object.keys(validateChannelForm({ ...telegram, botToken: "", chatId: "" }, true)).sort(),
    ).toEqual(["botToken", "chatId"]);
    expect(
      Object.keys(validateChannelForm({ ...telegram, botToken: "x", chatId: "ops" }, false)).sort(),
    ).toEqual(["botToken", "chatId"]);
    // Editing without a new token keeps the stored one.
    const edited = { ...telegram, botToken: "" };
    expect(validateChannelForm(edited, false)).toEqual({});
    expect(toChannelUpdate(edited, { ...edited, chatId: "@ops_alerts" })).toEqual({
      chatId: "@ops_alerts",
    });
    expect(toChannelUpdate(edited, telegram)).toEqual({ botToken: "123456:TESTsecretTESTsecret" });
  });

  it("labels events and reminders", () => {
    expect(eventsLabel(["tls_expiring", "down"])).toBe("Down, TLS certificate expiring");
    expect(reminderLabel(0)).toBe("Off");
    expect(reminderLabel(30)).toBe("Every 30 min");
    expect(reminderLabel(120)).toBe("Every 2 h");
  });
});
