import { expect, it } from "vitest";
import { byteSize, duration, fullDate, percent, tokens, usd } from "./format";

it("formats elapsed time without negative durations", () => {
  expect([-1000, 12000, 180000, 3900000].map(duration)).toEqual(["0s", "12s", "3m", "1h 05m"]);
});

it("formats bytes with the existing file size units", () => {
  expect([0n, 123n, 1024n, 1048576n, 1073741824n].map(byteSize))
    .toEqual(["0 bytes", "123 bytes", "1 KB", "1.0 MB", "1.0 GB"]);
});

it("formats tokens, cost and percentages", () => {
  expect([950, 8400, 120000, 1500000, 10000000].map(tokens)).toEqual(["950", "8.4k", "120k", "1.5M", "10M"]);
  expect(usd(1.235)).toBe("$1.24");
  expect(percent(85, 100)).toBe(85);
  expect(percent(1, 0)).toBe(0);
});

it("writes a full date the same way in every browser", () => {
  expect(fullDate(new Date(2026, 11, 5, 22, 5))).toBe("5 Dec 2026, 22:05");
});
