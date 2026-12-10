import { beforeEach, describe, expect, it } from "vitest";
import { rememberStatusReturn, takeStatusReturn } from "./statusReturn";

describe("status page return", () => {
  beforeEach(() => sessionStorage.clear());

  it("keeps a status page path once", () => {
    rememberStatusReturn("/status/acme");
    expect(takeStatusReturn()).toBe("/status/acme");
    expect(takeStatusReturn()).toBeNull();
  });

  it.each([
    "//evil.example",
    "https://evil.example/status/acme",
    "/status/acme/x",
    "/admin",
    "/status/a",
    null,
  ])("ignores %s", (next) => {
    rememberStatusReturn(next);
    expect(takeStatusReturn()).toBeNull();
  });
});
