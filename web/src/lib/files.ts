import { outputSize } from "../thread/Processes";

export const MAX_FILE = 8 * 1024 * 1024 - 4096;

export function pastedFiles(data: DataTransfer): File[] {
  if (data.types.includes("text/plain") && data.types.includes("text/html")) return [];
  return Array.from(data.files);
}

export function addFiles(files: File[]): { taken: File[]; error: string } {
  const taken = files.filter((f) => f.size <= MAX_FILE);
  const error = files.filter((f) => f.size > MAX_FILE).map((f) =>
    `${f.name} is ${outputSize(BigInt(f.size))}; the browser can send at most 8.0 MB. Put a bigger file into the project's folder and write its path.`,
  ).join("\n");
  return { taken, error };
}
