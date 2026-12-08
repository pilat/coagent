import { outputFiles } from "./client";

const READ_BYTES = 1024 * 1024;
const REVOKE_DELAY = 60_000;

export async function downloadFile(sessionId: bigint, outputId: bigint, name: string, progress: (bytes: bigint) => void) {
  const parts: Uint8Array<ArrayBuffer>[] = [];
  let offset = 0n;
  for (;;) {
    const { content, omittedBytes } = await outputFiles.getOutputFile({
      sessionId, outputId, offset, maxBytes: READ_BYTES,
    });
    if (!content.length && omittedBytes > 0n) throw new Error("The file read stopped before the end. Try again.");
    parts.push(content.slice());
    offset += BigInt(content.length);
    progress(offset);
    if (omittedBytes === 0n) break;
  }
  const url = URL.createObjectURL(new Blob(parts));
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  document.body.append(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(url), REVOKE_DELAY);
}
