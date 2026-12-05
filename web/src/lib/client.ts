import { Code, ConnectError, createClient, type Interceptor, type Transport } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import {
  DiscoveryService,
  OutputService,
  SessionService,
} from "../gen/coagent/v1/coagent_pb";
import { mockTransport } from "./mock";
import { forgetToken, getToken } from "./token";

/** `?mock` in the URL swaps the daemon for an in-memory router with demo data. */
export const MOCK = new URLSearchParams(window.location.search).has("mock");
// `?mock&face=light` shows the day face, as Setup's Light would.
if (MOCK) {
  const face = new URLSearchParams(window.location.search).get("face");
  if (face) document.documentElement.dataset.face = face;
}

// The token is read per call, so gate/forget take effect without rebuilding the transport.
const bearer: Interceptor = (next) => (req) => {
  const token = getToken();
  if (token) req.header.set("Authorization", `Bearer ${token}`);
  return next(req);
};

// Same origin as the page: the Vite dev server proxies /coagent.v1.* to the daemon.
const transport: Transport = MOCK
  ? mockTransport()
  : createConnectTransport({
      baseUrl: window.location.origin,
      interceptors: [bearer],
    });

export const sessions = createClient(SessionService, transport);
export const output = createClient(OutputService, transport);
export const discovery = createClient(DiscoveryService, transport);

/** Call from every catch block: returns to the token gate on Unauthenticated. */
export function handleApiError(err: unknown): string {
  const e = ConnectError.from(err);
  if (e.code === Code.Unauthenticated) {
    forgetToken("The daemon rejected the token. Paste a valid one.");
  }
  return e.rawMessage || e.message;
}

export function isAbort(err: unknown): boolean {
  return ConnectError.from(err).code === Code.Canceled;
}
