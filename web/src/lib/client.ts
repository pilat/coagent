import { Code, ConnectError, createClient, type Interceptor, type Transport } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import {
  DiscoveryService,
  OutputService,
  SessionService,
} from "../gen/coagent/v1/coagent_pb";
import { forgetToken, getToken } from "./token";

// The token is read per call, so gate/forget take effect without rebuilding the transport.
const bearer: Interceptor = (next) => (req) => {
  const token = getToken();
  if (token) req.header.set("Authorization", `Bearer ${token}`);
  return next(req);
};

// Same origin as the page: the daemon's loopback listener, or the Vite dev server proxying /coagent.v1.* to it.
const transport: Transport = createConnectTransport({
  baseUrl: window.location.origin,
  interceptors: [bearer],
});

const binaryTransport = createConnectTransport({
  baseUrl: window.location.origin,
  interceptors: [bearer],
  useBinaryFormat: true,
});

export const sessions = createClient(SessionService, transport);
export const files = createClient(SessionService, binaryTransport);
export const outputFiles = createClient(OutputService, binaryTransport);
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

export function isRefusal(err: unknown): boolean {
  return ConnectError.from(err).code === Code.FailedPrecondition;
}
