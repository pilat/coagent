import { Code, ConnectError } from "@connectrpc/connect";
import { useSyncExternalStore } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { handleApiError } from "./client";
import * as token from "./token";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(), useSyncExternalStore: vi.fn(),
}));

const refused = () => handleApiError(new ConnectError("no token", Code.Unauthenticated));

afterEach(() => {
  token.forgetToken();
  vi.restoreAllMocks();
});

it("returns to the sign-in page with a reason when the server refuses the token", () => {
  token.saveToken("old");
  refused();
  expect(token.getToken()).toBeNull();
  vi.mocked(useSyncExternalStore).mockImplementation((_subscribe, snapshot) => snapshot());
  expect(token.useAuth().notice).toBe("The server did not accept this token. Run coagent web on the host for a new link.");
});

it("does not call the token refused when a call ends after signing out", () => {
  token.forgetToken();
  const forget = vi.spyOn(token, "forgetToken");
  refused();
  expect(forget).not.toHaveBeenCalled();
});
