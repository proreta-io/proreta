import { ApiError, PLAN_LIMIT_PROBLEM_TYPE } from "../api/client";
import {
  emptyMonitorForm,
  mapServerErrors,
  toCreateRequest,
  toMonitorChanges,
  toMonitorRequest,
  validateHost,
  validatePort,
  validateMonitorForm,
  valuesFromMonitor,
  validateMonitorUrl,
  describeSetup,
  decodeSend,
  withHttps,
  withoutHttps,
  type MonitorFormValues,
} from "./monitorForm";
import { validateSlackUrl } from "./slack";

describe("validateMonitorUrl", () => {
  it.each([
    ["https://example.com/health", undefined],
    ["https://example.com:443/health", undefined],
    ["  https://example.com  ", undefined],
    ["", "Enter a URL."],
    ["example.com", "Enter a full URL, such as https://example.com/health."],
    ["http://example.com", "Use an https:// URL."],
    ["ftp://example.com", "Use an https:// URL."],
    ["https://user:pass@example.com", "Remove the user name and password from the URL."],
    ["https://user@example.com", "Remove the user name and password from the URL."],
    ["https://example.com:8443/", "Only port 443 is allowed."],
    [`https://example.com/${"a".repeat(2048)}`, "Use 2048 characters or fewer."],
  ])("%s -> %s", (url, expected) => {
    expect(validateMonitorUrl(url)).toBe(expected);
  });
});

describe("validateMonitorForm", () => {
  const valid = { ...emptyMonitorForm, name: "Website", url: "https://example.com" };

  it("accepts a valid form", () => {
    expect(validateMonitorForm(valid)).toEqual({});
  });

  it("checks the name length after trimming", () => {
    expect(validateMonitorForm({ ...valid, name: "   " }).name).toBe("Enter a name.");
    expect(validateMonitorForm({ ...valid, name: "a".repeat(80) }).name).toBeUndefined();
    expect(validateMonitorForm({ ...valid, name: "a".repeat(81) }).name).toBe(
      "Use 80 characters or fewer.",
    );
  });

  it("checks an exact expected status code", () => {
    const exact = { ...valid, expectedMode: "exact" as const };
    expect(validateMonitorForm({ ...exact, expectedCode: "204" })).toEqual({});
    expect(validateMonitorForm({ ...exact, expectedCode: "99" }).expectedStatus).toBeDefined();
    expect(validateMonitorForm({ ...exact, expectedCode: "301" }).expectedStatus).toBeDefined();
    expect(validateMonitorForm({ ...exact, expectedCode: "600" }).expectedStatus).toBeDefined();
    expect(validateMonitorForm({ ...valid, expectedCode: "x" })).toEqual({});
  });

  it.each(["2xx", "200", "204", "299", "400", "404", "599"])(
    "accepts expected status %s",
    (code) => {
      const exact = { ...valid, expectedMode: "exact" as const, expectedCode: code };
      expect(validateMonitorForm(exact)).toEqual({});
    },
  );

  it.each(["100", "101", "199", "300", "301", "399", "600", "20", "2000", "abc", ""])(
    "rejects expected status %j",
    (code) => {
      const exact = { ...valid, expectedMode: "exact" as const, expectedCode: code };
      expect(validateMonitorForm(exact).expectedStatus).toBe(
        "Use 2xx, a code from 200 to 299, or a code from 400 to 599",
      );
    },
  );

  it("counts the name in code points", () => {
    expect(validateMonitorForm({ ...valid, name: "😀".repeat(80) }).name).toBeUndefined();
    expect(validateMonitorForm({ ...valid, name: "😀".repeat(81) }).name).toBe(
      "Use 80 characters or fewer.",
    );
  });

  it("sends whether the monitor opens incidents", () => {
    expect(toMonitorRequest({ ...valid, incidentsEnabled: false }).incidentsEnabled).toBe(false);
    expect(toCreateRequest({ ...valid, incidentsEnabled: true }).incidentsEnabled).toBe(true);
  });

  it("builds the request body", () => {
    expect(
      toMonitorRequest({ ...valid, name: " Site ", expectedMode: "exact", expectedCode: "204" }),
    ).toEqual({
      name: "Site",
      http: {
        url: "https://example.com",
        expectedStatus: "204",
        failureThreshold: 2,
        method: "GET",
        headers: [],
      },
      notificationsEnabled: true,
      incidentsOnStatusPage: true,
      incidentsEnabled: true,
      pageOnCall: true,
      channelIds: [],
      location: { type: "cloud" },
    });
  });

  it("sends the content rule and the time limit only when set, and their removal", () => {
    const http = (over: Partial<typeof valid>) => toMonitorRequest({ ...valid, ...over }).http;
    expect(http({ contentValue: "ok", maxResponseMs: " 800 " })).toMatchObject({
      content: { mode: "contains", value: "ok" },
      maxResponseMs: 800,
    });
    expect(
      http({ contentMode: "json_field", contentField: " status ", contentValue: "ok" }),
    ).toMatchObject({ content: { mode: "json_field", field: "status", value: "ok" } });
    expect(http({ contentStored: true, maxResponseStored: true })).toMatchObject({
      content: { mode: "contains", value: "" },
      maxResponseMs: 0,
    });
  });

  it("checks the content rule and the time limit", () => {
    const errors = (over: Partial<typeof valid>) =>
      Object.keys(validateMonitorForm({ ...valid, ...over }));
    const json = { contentMode: "json_field", contentValue: "ok" } as const;
    expect(errors({ contentValue: "ok", maxResponseMs: "10000" })).toEqual([]);
    expect(errors({ ...json, contentField: "checks.0.status" })).toEqual([]);
    expect(errors({ ...json })).toEqual(["contentField"]);
    expect(errors({ ...json, contentField: "a..b" })).toEqual(["contentField"]);
    expect(errors({ ...json, contentField: "a.".repeat(10) + "a" })).toEqual(["contentField"]);
    expect(errors({ ...json, contentField: "a", contentValue: "" })).toEqual(["content"]);
    expect(errors({ contentValue: "a".repeat(513) })).toEqual(["content"]);
    expect(errors({ contentValue: "ok", method: "HEAD" })).toEqual(["content"]);
    for (const maxResponseMs of ["0", "10001", "1.5", "fast"]) {
      expect(errors({ maxResponseMs })).toEqual(["maxResponseMs"]);
    }
  });

  it("sends the location: always on edit, only for a Specula on create", () => {
    const atSpecula = { ...valid, speculaId: "s1" };
    expect(toMonitorRequest(atSpecula).location).toEqual({ type: "specula", speculaId: "s1" });
    expect(toCreateRequest(atSpecula).location).toEqual({ type: "specula", speculaId: "s1" });
    expect(toCreateRequest(valid)).not.toHaveProperty("location");
    expect(toMonitorRequest({ ...valid, type: "heartbeat" })).not.toHaveProperty("location");
  });

  it("checks the URL with the rules of where the monitor runs", () => {
    const private_ = { ...valid, url: "http://orders.shop.svc:8080/health" };
    expect(validateMonitorForm(private_).url).toBe("Use an https:// URL.");
    expect(validateMonitorForm({ ...private_, speculaId: "s1" }).url).toBeUndefined();
    expect(validateMonitorUrl("https://example.com:8443/", true)).toBeUndefined();
    expect(validateMonitorUrl("https://example.com:8443/")).toBe("Only port 443 is allowed.");
    expect(validateMonitorUrl("ftp://svc/", true)).toBe("Use an http:// or https:// URL.");
    expect(validateMonitorUrl("http://u:p@svc/", true)).toBe(
      "Remove the user name and password from the URL.",
    );
  });

  it("sends a stored header by name only and a body only when it was touched", () => {
    const stored = { ...valid, method: "POST" as const, bodyStored: true };
    const kept = toMonitorRequest({
      ...stored,
      headers: [
        { name: "Authorization", value: "", stored: true },
        { name: "X-New", value: "v", stored: false },
        { name: "X-Replaced", value: "new", stored: true },
      ],
    });
    expect(kept.http?.headers).toEqual([
      { name: "Authorization" },
      { name: "X-New", value: "v" },
      { name: "X-Replaced", value: "new" },
    ]);
    expect(kept.http).not.toHaveProperty("body");
    expect(toMonitorRequest({ ...stored, bodyDirty: true, body: "" }).http?.body).toBe("");
    expect(toMonitorRequest({ ...valid, method: "POST", body: "x" }).http?.body).toBe("x");
  });

  it("sends only what differs from the opened form", () => {
    const opened: MonitorFormValues = {
      ...valid,
      method: "POST",
      headers: [{ name: "Authorization", value: "", stored: true }],
      bodyStored: true,
      contentValue: "ok",
      contentStored: true,
      channelIds: ["c1"],
      projectId: "p1",
    };
    const changes = (over: Partial<MonitorFormValues>) =>
      toMonitorChanges(opened, { ...opened, ...over });
    expect(changes({})).toEqual({});
    expect(changes({ name: "New" })).toEqual({ name: "New" });
    expect(changes({ speculaId: "s1" })).toEqual({
      location: { type: "specula", speculaId: "s1" },
    });
    expect(changes({ failureThreshold: 3, projectId: "p2" })).toEqual({
      projectId: "p2",
      http: { failureThreshold: 3 },
    });
    // A rule and a list are one value: they go whole.
    expect(changes({ contentMode: "not_contains" })).toEqual({
      http: { content: { mode: "not_contains", value: "ok" } },
    });
    expect(
      changes({ headers: [...opened.headers, { name: "X-New", value: "v", stored: false }] }),
    ).toEqual({ http: { headers: [{ name: "Authorization" }, { name: "X-New", value: "v" }] } });
    expect(changes({ bodyDirty: true, body: "" })).toEqual({ http: { body: "" } });
  });

  it("asks for the stored secrets again when the target moves", () => {
    const opened: MonitorFormValues = {
      ...valid,
      url: "https://example.com/health",
      method: "POST",
      speculaId: "s1",
      headers: [{ name: "Authorization", value: "", stored: true }],
      bodyStored: true,
    };
    const errs = (over: Partial<MonitorFormValues>, from = opened) =>
      validateMonitorForm({ ...from, ...over }, from);
    expect(errs({ url: "https://example.com/other" })).toEqual({});
    for (const moved of [
      { url: "https://other.example.com/health" },
      { url: "http://example.com/health" },
      { speculaId: "s2" },
      { speculaId: "" },
    ]) {
      expect(errs(moved)).toEqual({
        headers: expect.stringMatching(/^Header 1: .* enter the value again, or remove it\.$/),
        body: expect.stringMatching(/^The host, .* enter the value again, or remove it\.$/),
      });
      expect(
        errs({
          ...moved,
          headers: [{ name: "Authorization", value: "again", stored: true }],
          bodyDirty: true,
        }),
      ).toEqual({});
      expect(errs({ ...moved, headers: [], bodyDirty: true })).toEqual({});
    }
    // From http to https the values are safer than before.
    const plain = { ...opened, url: "http://example.com/health" };
    expect(errs({ url: "https://example.com/health" }, plain)).toEqual({});
  });

  it("sends the limits of a tcp reply together with a new rule", () => {
    const tcp: MonitorFormValues = { ...valid, type: "tcp", host: "db.example.com", port: "5432" };
    expect(toMonitorChanges(tcp, { ...tcp, port: "5433" })).toEqual({ tcp: { port: 5433 } });
    expect(toMonitorChanges(tcp, { ...tcp, expectValue: "ok" })).toEqual({
      tcp: {
        expect: { mode: "contains", value: "ok" },
        readTimeoutSeconds: 5,
        maxResponseBytes: 4096,
      },
    });
  });

  it("checks the method, headers and body", () => {
    const row = (name: string, value = "v") => ({ name, value, stored: false });
    const errs = (over: Partial<MonitorFormValues>) => validateMonitorForm({ ...valid, ...over });
    expect(errs({ method: "POST", headers: [row("Authorization")], body: "{}" })).toEqual({});
    expect(errs({ body: "x" }).body).toMatch(/GET request cannot have a body/);
    expect(errs({ method: "HEAD", bodyStored: true }).body).toMatch(/HEAD request/);
    expect(
      errs({ method: "HEAD", bodyStored: true, bodyDirty: true, body: "" }).body,
    ).toBeUndefined();
    expect(errs({ method: "POST", body: "a".repeat(64 * 1024 + 1) }).body).toBe(
      "Use 64 KiB or less.",
    );
    expect(errs({ headers: [row("Bad Name")] }).headers).toMatch(/Header 1: enter a valid/);
    expect(errs({ headers: [row("Host")] }).headers).toBe("Header 1: Host cannot be set.");
    expect(errs({ headers: [row("proxy-authorization")] }).headers).toMatch(/cannot be set/);
    expect(errs({ headers: [row("X-A"), row("x-a")] }).headers).toBe(
      "Header 2: x-a is already set.",
    );
    expect(errs({ headers: [row("X-A", "a\nb")] }).headers).toMatch(/control characters/);
    expect(errs({ headers: [row("X-A", "")] }).headers).toBe("Header 1: enter a value.");
    expect(errs({ headers: [{ name: "X-A", value: "", stored: true }] }).headers).toBeUndefined();
    expect(errs({ headers: Array.from({ length: 11 }, (_, i) => row(`X-${i}`)) }).headers).toBe(
      "Use at most 10 headers.",
    );
  });

  it("describes a non-GET method", () => {
    const text = describeSetup({ ...valid, method: "POST" })
      .map((p) => p.text)
      .join("");
    expect(text).toMatch(/^Sends POST to example\.com every minute/);
  });
});

describe("mapServerErrors", () => {
  const apiError = (status: number, fieldErrors: { field: string; message: string }[]) =>
    new ApiError({ type: "x", title: "Validation failed", status, fieldErrors });

  it("maps header errors to the headers", () => {
    const mapped = mapServerErrors(
      new ApiError({
        type: "x",
        title: "Validation failed",
        status: 422,
        fieldErrors: [
          { field: "http.headers[1].value", message: "must not contain control characters" },
          { field: "http.body", message: "is not allowed with GET or HEAD" },
        ],
      }),
    );
    expect(mapped.fields.headers).toBe("Header 2: must not contain control characters");
    expect(mapped.fields.body).toBe("Is not allowed with GET or HEAD");
  });

  it("maps a Specula error to the Run from field", () => {
    const mapped = mapServerErrors(
      new ApiError({
        type: "x",
        title: "Validation failed",
        status: 422,
        fieldErrors: [
          {
            field: "location.speculaId",
            message: "does not exist or is not available to this project",
          },
        ],
      }),
    );
    expect(mapped.fields.speculaId).toBe("Does not exist or is not available to this project");
  });

  it("puts known field errors next to fields", () => {
    expect(
      mapServerErrors(
        apiError(422, [
          { field: "http.url", message: "host resolves to a private address" },
          { field: "name", message: "is required" },
          { field: "heartbeat.graceSeconds", message: "must be between 0 and 3600 seconds" },
        ]),
      ),
    ).toEqual({
      fields: {
        url: "Host resolves to a private address",
        name: "Is required",
        graceSeconds: "Must be between 0 and 3600 seconds",
      },
    });
  });

  it("reports unknown fields in the general message", () => {
    const mapped = mapServerErrors(
      apiError(422, [
        { field: "http.intervalSeconds", message: "60" },
        { field: "constructor", message: "x" },
      ]),
    );
    expect(mapped.general).toBe("http.intervalSeconds: 60 constructor: x");
  });

  it("uses the problem for errors without fields", () => {
    const conflict = new ApiError({
      type: "x",
      title: "Conflict",
      status: 409,
      detail: "The monitor was changed meanwhile.",
    });
    expect(mapServerErrors(conflict)).toEqual({
      fields: {},
      general: "The monitor was changed meanwhile.",
    });
  });

  it("explains a plan limit in plain words", () => {
    const limit = new ApiError({
      type: PLAN_LIMIT_PROBLEM_TYPE,
      title: "Plan limit reached",
      status: 409,
      detail: "The Free plan allows at most 3 monitors.",
      limit: "monitors",
      max: 3,
    });
    expect(mapServerErrors(limit)).toEqual({
      fields: {},
      general:
        "Your plan allows at most 3 monitors, and the limit is reached. Delete a monitor to add a new one.",
    });
  });
});

describe("validateSlackUrl", () => {
  it.each([
    ["https://hooks.slack.com/services/T0/B0/x", undefined],
    ["", "Enter the webhook URL."],
    ["https://hooks.slack.com/services/", expect.stringContaining("Incoming Webhook")],
    ["https://example.com/services/x", expect.stringContaining("Incoming Webhook")],
  ])("%s", (url, expected) => {
    expect(validateSlackUrl(url)).toEqual(expected);
  });
});

describe("withHttps and withoutHttps", () => {
  it("adds https:// unless the user typed a scheme", () => {
    expect(withHttps("example.com/health")).toBe("https://example.com/health");
    expect(withHttps(" https://example.com ")).toBe("https://example.com");
    expect(withHttps("http://example.com")).toBe("http://example.com");
    expect(withHttps("  ")).toBe("");
    expect(withoutHttps("https://example.com/")).toBe("example.com/");
    expect(withoutHttps("http://example.com/")).toBe("http://example.com/");
  });
});

describe("describeSetup", () => {
  const sentence = (v: Partial<MonitorFormValues>) =>
    describeSetup({ ...emptyMonitorForm, ...v })
      .map((p) => p.text)
      .join("");

  it("describes an HTTP check, with placeholders until it is filled in", () => {
    expect(sentence({})).toBe(
      "Checks your URL every minute and sends an alert after 2 failures in a row.",
    );
    expect(
      sentence({
        url: "https://example.com/health",
        expectedMode: "exact",
        expectedCode: "204",
        failureThreshold: 1,
        notificationsEnabled: false,
        incidentsOnStatusPage: true,
        incidentsEnabled: true,
        pageOnCall: true,
      }),
    ).toBe(
      "Checks example.com/health every minute, expects HTTP 204, and marks it down after the first failure.",
    );
    expect(describeSetup(emptyMonitorForm).some((p) => p.blank)).toBe(true);
  });

  it("describes a watchdog", () => {
    expect(
      sentence({ type: "heartbeat", expectedIntervalSeconds: "900", graceSeconds: "120" }),
    ).toBe("Expects a ping every 15 min and sends an alert if one is more than 2 min late.");
    expect(sentence({ type: "heartbeat", expectedIntervalSeconds: "60", graceSeconds: "0" })).toBe(
      "Expects a ping every 1 min and sends an alert the moment one is late.",
    );
  });
});

describe("tcp monitors", () => {
  const tcp = {
    ...emptyMonitorForm,
    type: "tcp" as const,
    name: "DB",
    host: "db.example.com",
    port: "5432",
  };

  it.each([
    ["db.example.com", undefined],
    ["10.0.0.5", undefined],
    ["::1", undefined],
    ["", "Enter a host name or an IP address."],
    ["https://db.example.com", "Enter only the host: no http://, path, user name or spaces."],
    ["db.example.com/x", "Enter only the host: no http://, path, user name or spaces."],
    ["user@db.example.com", "Enter only the host: no http://, path, user name or spaces."],
    ["db example", "Enter only the host: no http://, path, user name or spaces."],
    ["a".repeat(256), "Use 255 characters or fewer."],
  ])("host %s -> %s", (host, expected) => {
    expect(validateHost(host)).toBe(expected);
  });

  it.each([
    ["5432", true],
    ["1", true],
    ["65535", true],
    ["0", false],
    ["65536", false],
    ["", false],
    ["54x", false],
    ["-1", false],
  ])("port %s", (port, ok) => {
    expect(validatePort(port) === undefined).toBe(ok);
  });

  it("validates only the tcp fields and ignores the http ones", () => {
    expect(validateMonitorForm(tcp)).toEqual({});
    expect(validateMonitorForm({ ...tcp, host: "", port: "x", failureThreshold: 4 })).toEqual({
      host: "Enter a host name or an IP address.",
      port: "Enter a port from 1 to 65535.",
      failureThreshold: "Choose 1, 2 or 3 failed checks.",
    });
  });

  it("sends the tcp sub-object, and a location only for a Specula", () => {
    expect(toCreateRequest(tcp)).toEqual({
      type: "tcp",
      name: "DB",
      tcp: { host: "db.example.com", port: 5432, failureThreshold: 2 },
      notificationsEnabled: true,
      incidentsOnStatusPage: true,
      incidentsEnabled: true,
      pageOnCall: true,
      channelIds: [],
    });
    expect(toCreateRequest({ ...tcp, speculaId: "s1" })).toMatchObject({
      location: { type: "specula", speculaId: "s1" },
    });
    // An edit always states the location, so a monitor can move back to Proreta's cloud.
    expect(toMonitorRequest(tcp)).toMatchObject({
      location: { type: "cloud" },
      tcp: { port: 5432 },
    });
    expect(toMonitorRequest(tcp)).not.toHaveProperty("http");
  });

  it("fills the form from a stored monitor and maps server errors to its fields", () => {
    const stored = {
      type: "tcp",
      name: "DB",
      notificationsEnabled: true,
      incidentsOnStatusPage: true,
      incidentsEnabled: true,
      pageOnCall: true,
      channelIds: [],
      projectId: "p",
      location: { type: "cloud" },
      tcp: {
        host: "db.example.com",
        port: 5432,
        intervalSeconds: 60,
        timeoutSeconds: 10,
        failureThreshold: 3,
        lastResponseMs: null,
      },
    } as unknown as Parameters<typeof valuesFromMonitor>[0];
    expect(valuesFromMonitor(stored)).toMatchObject({
      type: "tcp",
      host: "db.example.com",
      port: "5432",
      failureThreshold: 3,
    });
    const err = new ApiError({
      type: "x",
      title: "Validation failed",
      status: 422,
      fieldErrors: [{ field: "tcp.host", message: "host must be a public address" }],
    });
    expect(mapServerErrors(err).fields).toEqual({ host: "Host must be a public address" });
  });
});

describe("tcp send and expect", () => {
  const base: MonitorFormValues = {
    ...emptyMonitorForm,
    type: "tcp",
    name: "Svc",
    host: "svc.prod.svc",
    port: "3000",
  };

  it("decodes the bytes to send in each encoding", () => {
    expect(decodeSend("hex", "00 00 00 1a")).toEqual(Uint8Array.from([0, 0, 0, 0x1a]));
    expect(decodeSend("base64", "AAEC")).toEqual(Uint8Array.from([0, 1, 2]));
    expect(decodeSend("text", "ping")).toEqual(new TextEncoder().encode("ping"));
    expect(typeof decodeSend("hex", "abc")).toBe("string");
    expect(typeof decodeSend("hex", "zz")).toBe("string");
    expect(typeof decodeSend("base64", "***")).toBe("string");
  });

  it("sends nothing extra for a plain check", () => {
    expect(toCreateRequest(base)).toMatchObject({ tcp: { host: "svc.prod.svc", port: 3000 } });
    expect(toCreateRequest(base).tcp).not.toHaveProperty("expect");
    expect(toCreateRequest(base).tcp).not.toHaveProperty("send");
    expect(toCreateRequest(base).tcp).not.toHaveProperty("readTimeoutSeconds");
  });

  it("sends the bytes, the rule and the limits", () => {
    const v = {
      ...base,
      sendEncoding: "hex" as const,
      send: "0000001a",
      sendDirty: true,
      expectMode: "contains" as const,
      expectValue: '"status":"ok"',
    };
    expect(validateMonitorForm(v)).toEqual({});
    expect(toCreateRequest(v).tcp).toEqual({
      host: "svc.prod.svc",
      port: 3000,
      failureThreshold: 2,
      send: { encoding: "hex", value: "0000001a" },
      expect: { mode: "contains", value: '"status":"ok"' },
      readTimeoutSeconds: 5,
      maxResponseBytes: 4096,
    });
  });

  it("needs a rule when something is sent, and checks the fields", () => {
    const sending = { ...base, send: "ping", sendDirty: true };
    expect(validateMonitorForm(sending).expect).toBe("Enter what the reply must contain.");
    expect(validateMonitorForm({ ...sending, sendEncoding: "hex" }).send).toMatch(/hex digits/);
    expect(
      validateMonitorForm({ ...base, expectValue: "ok", readTimeoutSeconds: "11" })
        .readTimeoutSeconds,
    ).toMatch(/1 to 10/);
    expect(
      validateMonitorForm({ ...base, expectValue: "ok", maxResponseBytes: "0" }).maxResponseBytes,
    ).toMatch(/1 to 65536/);
    // Without a probe the limits are not looked at.
    expect(validateMonitorForm({ ...base, readTimeoutSeconds: "x" })).toEqual({});
  });

  it("keeps stored bytes unless replaced, and sends the removal of a stored rule", () => {
    const stored = {
      ...base,
      sendStored: true,
      expectStored: true,
      expectValue: "ok",
      readTimeoutSeconds: "5",
      maxResponseBytes: "4096",
    };
    expect(validateMonitorForm(stored)).toEqual({});
    expect(toMonitorRequest(stored).tcp).not.toHaveProperty("send");
    expect(toMonitorRequest({ ...stored, sendDirty: true, send: "" }).tcp).toMatchObject({
      send: { value: "" },
    });
    expect(toMonitorRequest({ ...stored, expectValue: "" }).tcp).toMatchObject({
      expect: { value: "" },
    });
  });

  it("maps the server's field errors", () => {
    const err = new ApiError({
      type: "x",
      title: "Validation failed",
      status: 422,
      fieldErrors: [
        {
          field: "tcp.send",
          message: "the host or port changed: send the value again, or remove it",
        },
        { field: "tcp.expect", message: "is not a valid regular expression" },
      ],
    });
    expect(mapServerErrors(err).fields).toEqual({
      send: "The host or port changed: send the value again, or remove it",
      expect: "Is not a valid regular expression",
    });
  });

  it("fills the form from a stored monitor", () => {
    const v = valuesFromMonitor({
      type: "tcp",
      name: "Svc",
      notificationsEnabled: true,
      incidentsOnStatusPage: true,
      incidentsEnabled: true,
      pageOnCall: true,
      channelIds: [],
      projectId: "p",
      tcp: {
        host: "h",
        port: 1,
        intervalSeconds: 60,
        timeoutSeconds: 10,
        failureThreshold: 2,
        lastResponseMs: null,
        sendSet: true,
        expect: { mode: "regex", value: "ok|ready" },
        readTimeoutSeconds: 3,
        maxResponseBytes: 100,
      },
    } as never);
    expect(v).toMatchObject({
      sendStored: true,
      sendDirty: false,
      send: "",
      expectMode: "regex",
      expectValue: "ok|ready",
      expectStored: true,
      readTimeoutSeconds: "3",
      maxResponseBytes: "100",
    });
  });
});
