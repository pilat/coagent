export function ago(ms: number): string {
  const m = Math.floor(Math.max(0, Date.now() - ms) / 60_000);
  if (m < 1) return "now";
  if (m < 60) return m + "m";
  if (m < 1440) return Math.floor(m / 60) + "h";
  if (m < 10080) return Math.floor(m / 1440) + "d";
  return Math.floor(m / 10080) + "w";
}

export function duration(ms: number): string {
  const s = Math.max(0, Math.round(ms / 1000));
  const m = Math.floor(s / 60);
  if (m >= 60) return `${Math.floor(m / 60)}h ${String(m % 60).padStart(2, "0")}m`;
  return m ? `${m}m` : `${s}s`;
}

/** 25 Dec 2026, 22:35: the same words in every browser. */
export const fullDate = (at: Date) =>
  at.toLocaleString("en-GB", { day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" });

const midnight = (date: Date) => new Date(date.getFullYear(), date.getMonth(), date.getDate()).getTime();
const NEAR: Record<number, string> = { [-1]: "yesterday", 0: "today", 1: "tomorrow" };

export function dayWords(at: Date, now = new Date()): string {
  const time = at.toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });
  const days = Math.round((midnight(at) - midnight(now)) / 86_400_000);
  const near = Math.abs(days) < 7;
  const day = at.toLocaleDateString("en-GB", near ? { weekday: "short" } : { day: "numeric", month: "short" });
  return `${NEAR[days] ?? day} ${time}`;
}

export function pastWords(at: Date, now = new Date()): string {
  return midnight(at) === midnight(now) ? ago(at.getTime()) : dayWords(at, now);
}

/** The same in a sentence: 2 min ago, 3 h ago, yesterday 21:27. */
export function agoWords(at: Date, now = new Date()): string {
  if (midnight(at) !== midnight(now)) return dayWords(at, now);
  const minutes = Math.floor((now.getTime() - at.getTime()) / 60_000);
  if (minutes < 1) return "just now";
  return minutes < 60 ? `${minutes} min ago` : `${Math.floor(minutes / 60)} h ago`;
}

/** 2nd, 3rd, 11th. */
export function ordinal(n: number): string {
  const ending = Math.floor(n / 10) % 10 === 1 ? undefined : ["st", "nd", "rd"][(n % 10) - 1];
  return `${n}${ending ?? "th"}`;
}

export function byteSize(bytes: bigint): string {
  const n = Number(bytes);
  if (n >= 1024 ** 3) return `${(n / 1024 ** 3).toFixed(1)} GB`;
  if (n >= 1024 ** 2) return `${(n / 1024 ** 2).toFixed(1)} MB`;
  if (n >= 1024) return `${Math.round(n / 1024)} KB`;
  return `${n} bytes`;
}

export function tokens(n: number): string {
  if (n >= 1e6) return (n / 1e6).toFixed(n >= 1e7 ? 0 : 1).replace(/\.0$/, "") + "M";
  if (n >= 1e5) return Math.round(n / 1e3) + "k";
  if (n >= 1e3) return (n / 1e3).toFixed(1).replace(/\.0$/, "") + "k";
  return String(n);
}

export const usd = (x: number) => "$" + x.toFixed(2);

export const percent = (part: number, whole: number) => (whole ? Math.round((part / whole) * 100) : 0);
