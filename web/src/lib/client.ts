import { Code, ConnectError, createClient, type Interceptor, type Transport } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import {
  ConfigurationService,
  DiscoveryService,
  OutputService,
  PipelineService,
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
export const configuration = createClient(ConfigurationService, transport);
export const pipelines = createClient(PipelineService, transport);

/** Call from every catch block: returns to the token gate on Unauthenticated. */
export function handleApiError(err: unknown): string {
  const e = ConnectError.from(err);
  // A call that is still on its way when the operator signs out is no refusal of the token.
  if (e.code === Code.Unauthenticated && getToken()) {
    forgetToken("The server did not accept this token. Run coagent web on the host for a new link.");
  }
  return e.rawMessage || e.message;
}

export function isAbort(err: unknown): boolean {
  return ConnectError.from(err).code === Code.Canceled;
}

/** Somebody else changed the thing first. */
export function isStale(err: unknown): boolean {
  return ConnectError.from(err).code === Code.Aborted;
}

export function isRefusal(err: unknown): boolean {
  return ConnectError.from(err).code === Code.FailedPrecondition;
}
