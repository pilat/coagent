// The daemon puts a fresh nonce into each page; the dev server leaves the placeholder and sends no policy.
const nonce = globalThis.document?.querySelector<HTMLMetaElement>("meta[property='csp-nonce']")?.nonce ?? "";

// react-remove-scroll, under Modal, reads the nonce for its own style element from this global.
Object.assign(globalThis, { __webpack_nonce__: nonce });

export const styleNonce = () => nonce;
