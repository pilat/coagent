const HOST = /^(?=.{1,253}$)([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$/;

/** The host of a pasted address: no scheme, sign-in, port, path or final dot, in lower case. */
export function cleanHost(text: string): string {
  const address = text.trim().toLowerCase().replace(/^[a-z][a-z0-9+.-]*:\/\//, "");
  const place = address.split(/[/?#]/)[0].split("@").pop() ?? "";
  return place.replace(/:\d*$/, "").replace(/\.$/, "");
}

/** The rule the server has for a host a secret may go to. */
export const isHost = (host: string) => HOST.test(host);
