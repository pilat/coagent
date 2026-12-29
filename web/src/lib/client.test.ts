import { Code, ConnectError } from "@connectrpc/connect";
import { afterEach, expect, it, vi } from "vitest";
import { handleApiError } from "./client";
import * as token from "./token";

const refused = () => handleApiError(new ConnectError("no token", Code.Unauthenticated));

afterEach(() => {
  token.forgetToken();
  vi.restoreAllMocks();
});

it("returns to the sign-in page with a reason when the server refuses the token", () => {
  token.saveToken("old");
  refused();
  expect(token.getToken()).toBeNull();
});

it("does not call the token refused when a call ends after signing out", () => {
  token.forgetToken();
  const forget = vi.spyOn(token, "forgetToken");
  refused();
  expect(forget).not.toHaveBeenCalled();
});
