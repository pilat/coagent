import { expect, it } from "vitest";
import { cleanHost, isHost } from "./hosts";

it.each([
  ["https://Events.PagerDuty.com/v2", "events.pagerduty.com"],
  ["api.github.com:443", "api.github.com"],
  ["https://user:word@api.github.com?x=1", "api.github.com"],
  ["api.github.com.", "api.github.com"],
])("takes the host out of %s", (typed, host) => {
  expect(cleanHost(typed)).toBe(host);
  expect(isHost(host)).toBe(true);
});

it.each(["*.pagerduty.com", "localhost", "10.0.0.7", ""])("does not take %s for a host", (typed) => {
  expect(isHost(cleanHost(typed))).toBe(false);
});
