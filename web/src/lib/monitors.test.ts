import type { HttpMonitor, MonitorList, MonitorListItem } from "../api/endpoints";
import {
  checkSettings,
  requestSummary,
  downReason,
  failureStreak,
  monitorState,
  quietState,
  statusLine,
  statusText,
  summaryLine,
  summaryParts,
  totalMonitors,
} from "./monitors";

const now = Date.parse("2026-10-20T14:30:00Z");

const httpSettings = (over: Partial<HttpMonitor> = {}): HttpMonitor => ({
  url: "https://example.com",
  intervalSeconds: 60,
  timeoutSeconds: 10,
  expectedStatus: "2xx",
  method: "GET",
  headerNames: [],
  bodySet: false,
  failureThreshold: 2,
  tlsExpiresAt: null,
  lastResponseMs: 120,
  ...over,
});

function item(over: Partial<MonitorListItem>): MonitorListItem {
  return {
    id: "m",
    projectId: "p-default",
    name: "Website",
    type: "http",
    notificationsEnabled: true,
    incidentsOnStatusPage: true,
    incidentsEnabled: true,
    pageOnCall: true,
    paused: false,
    status: "up",
    statusSince: "2026-10-20T10:00:00Z",
    lastErrorKind: null,
    lastCheckedAt: "2026-10-20T14:29:20Z",
    ongoingIncident: null,
    uptime24h: 100,
    http: httpSettings(),
    ...over,
  };
}

describe("summaryLine", () => {
  it("counts monitors by state", () => {
    const list: MonitorList = {
      summary: { up: 1, down: 1, paused: 1, unknown: 0 },
      items: [item({ id: "a" }), item({ id: "b" }), item({ id: "c" })],
      nextCursor: null,
    };
    expect(summaryLine(list)).toBe("3 monitors · 1 up · 1 down · 1 paused");
  });

  it("uses the singular and adds pending monitors when there are some", () => {
    const list: MonitorList = {
      summary: { up: 0, down: 0, paused: 0, unknown: 1 },
      items: [item({ status: "unknown" })],
      nextCursor: null,
    };
    expect(summaryLine(list)).toBe("1 monitor · 0 up · 0 down · 0 paused · 1 pending");
  });
});

describe("a partly loaded list", () => {
  const partial: MonitorList = {
    summary: { up: 5, down: 0, paused: 1, unknown: 0 },
    items: [item({ id: "a", uptime24h: 99.5, name: "API" })],
    nextCursor: "next",
  };

  it("counts every monitor from the summary, not the loaded ones", () => {
    expect(totalMonitors(partial)).toBe(6);
    expect(summaryLine(partial)).toBe("6 monitors · 5 up · 0 down · 1 paused");
  });

  it("says the figures cover the monitors shown, and is not fooled by paused ones on page one", () => {
    expect(quietState(partial)?.detail).toBe(
      "Lowest uptime in the last 24 hours among the monitors shown: 99.5%, API.",
    );
    const pausedFirst = { ...partial, items: [item({ paused: true })] };
    expect(quietState(pausedFirst)?.title).toBe("Everything is up.");
  });
});

describe("statusText", () => {
  it("shows the down duration and plain labels otherwise", () => {
    expect(statusText(item({ status: "down", statusSince: "2026-10-20T14:18:00Z" }), now)).toBe(
      "Down 12 min",
    );
    expect(statusText(item({ status: "up" }), now)).toBe("Up");
    expect(statusText(item({ status: "unknown" }), now)).toBe("Pending");
    expect(statusText(item({ status: "down", paused: true }), now)).toBe("Paused");
  });
});

describe("statusLine", () => {
  const down = {
    paused: false,
    status: "down" as const,
    statusSince: "2026-10-20T14:18:00Z",
    lastErrorKind: "unexpected_status",
  };

  it("uses the HTTP code of the latest failed check", () => {
    const check = {
      checkedAt: "2026-10-20T14:29:00Z",
      location: "home",
      ok: false,
      httpStatus: 503,
      responseMs: 80,
      errorKind: "unexpected_status",
    };
    expect(statusLine(down, check, now)).toBe("Down for 12 min · HTTP 503 · since 14:18");
  });

  it("names the failed content check or time limit, not the good HTTP code", () => {
    const check = {
      checkedAt: "2026-10-20T14:29:00Z",
      location: "home",
      ok: false,
      httpStatus: 200,
      responseMs: 900,
    };
    for (const [errorKind, text] of [
      ["unexpected_content", "Content check failed"],
      ["unreadable_content", "Content cannot be checked"],
      ["content_too_large", "Answer too large to check"],
      ["slow_response", "Slower than the time limit"],
    ] as const) {
      expect(statusLine({ ...down, lastErrorKind: errorKind }, { ...check, errorKind }, now)).toBe(
        `Down for 12 min · ${text} · since 14:18`,
      );
    }
  });

  it("falls back to the error kind", () => {
    expect(statusLine({ ...down, lastErrorKind: "timeout" }, undefined, now)).toBe(
      "Down for 12 min · Timeout · since 14:18",
    );
  });

  it("describes up, unknown and paused monitors", () => {
    expect(statusLine({ ...down, status: "up" }, undefined, now)).toBe(
      "Up for 12 min · since 14:18",
    );
    expect(statusLine({ ...down, status: "unknown" }, undefined, now)).toBe(
      "Waiting for the first check",
    );
    expect(
      statusLine(
        {
          ...down,
          status: "unknown",
          location: { type: "specula", speculaName: "Office", upgradeRequired: true },
        },
        undefined,
        now,
      ),
    ).toBe("Not checked. The Specula needs an upgrade to run this check");
    expect(statusLine({ ...down, paused: true }, undefined, now)).toMatch(/^Paused/);
  });
});

describe("monitorState", () => {
  it("prefers paused, maps unknown to pending", () => {
    expect(monitorState(item({ paused: true, status: "down" }))).toBe("paused");
    expect(monitorState(item({ status: "unknown" }))).toBe("pending");
    expect(monitorState(item({ status: "down" }))).toBe("down");
  });
});

describe("summaryParts", () => {
  it("marks the down part only when something is down", () => {
    const list = (down: number): MonitorList => ({
      summary: { up: 1, down, paused: 0, unknown: 0 },
      items: [item({})],
      nextCursor: null,
    });
    expect(summaryParts(list(0)).some((p) => p.down)).toBe(false);
    expect(summaryParts(list(2)).filter((p) => p.down)).toEqual([{ text: "2 down", down: true }]);
  });
});

describe("quietState", () => {
  const list = (items: MonitorListItem[], down = 0, unknown = 0): MonitorList => ({
    summary: { up: items.length, down, paused: 0, unknown },
    items,
    nextCursor: null,
  });

  it("is quiet only when nothing is down", () => {
    expect(quietState(list([item({ status: "down" })], 1))).toBeNull();
    expect(quietState(list([item({})]))?.title).toBe("Everything is up.");
  });

  it("does not claim everything is up while some are pending, or when all are paused", () => {
    expect(quietState(list([item({ status: "unknown" })], 0, 1))?.title).toBe("Nothing is down.");
    const allPaused: MonitorList = {
      summary: { up: 0, down: 0, paused: 1, unknown: 0 },
      items: [item({ paused: true })],
      nextCursor: null,
    };
    expect(quietState(allPaused)).toBeNull();
  });

  it("names the lowest uptime when some checks failed", () => {
    expect(quietState(list([item({ uptime24h: 100 }), item({ uptime24h: null })]))?.detail).toBe(
      "No failed checks in the last 24 hours.",
    );
    expect(
      quietState(list([item({ name: "API", uptime24h: 99.2 }), item({ uptime24h: 99.9 })]))?.detail,
    ).toBe("Lowest uptime in the last 24 hours: 99.2%, API.");
  });
});

describe("downReason", () => {
  it("states the timeout and falls back to the error kind", () => {
    expect(
      downReason(item({ lastErrorKind: "timeout", http: httpSettings({ timeoutSeconds: 10 }) })),
    ).toBe("Timed out after 10 s");
    expect(downReason(item({ lastErrorKind: "dns" }))).toBe("DNS lookup failed");
  });
});

describe("failureStreak", () => {
  const check = (ok: boolean, at: string) => ({
    checkedAt: at,
    location: "home",
    ok,
    httpStatus: ok ? 200 : 503,
    responseMs: 100,
    errorKind: ok ? null : "unexpected_status",
  });

  it("counts failures before the newest success", () => {
    const streak = failureStreak([check(false, "3"), check(false, "2"), check(true, "1")]);
    expect(streak.count).toBe(2);
    expect(streak.all).toBe(false);
    expect(streak.lastSuccess?.checkedAt).toBe("1");
  });

  it("says when every loaded check failed", () => {
    expect(failureStreak([check(false, "2"), check(false, "1")])).toEqual({ count: 2, all: true });
  });
});

describe("checkSettings", () => {
  it("describes the HTTP check", () => {
    expect(checkSettings(httpSettings())).toBe(
      "every 60 s · 10 s timeout · expects 2xx · alerts after 2 failed checks",
    );
    expect(checkSettings(httpSettings({ expectedStatus: "204", failureThreshold: 1 }))).toBe(
      "every 60 s · 10 s timeout · expects HTTP 204 · alerts on the first failure",
    );
  });
});

describe("requestSummary", () => {
  it("is empty for a plain GET", () => {
    expect(requestSummary(httpSettings())).toBeUndefined();
  });

  it("lists the method, header names and a hidden body", () => {
    expect(
      requestSummary(
        httpSettings({ method: "POST", headerNames: ["Authorization", "X-Env"], bodySet: true }),
      ),
    ).toBe("POST · headers: Authorization, X-Env · body set (hidden)");
    expect(requestSummary(httpSettings({ headerNames: ["X-A"] }))).toBe("headers: X-A");
  });
});
