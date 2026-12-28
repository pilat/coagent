export function ago(ms: number): string {
  const m = Math.floor(Math.max(0, Date.now() - ms) / 60_000);
  if (m < 1) return "now";
  if (m < 60) return m + "m";
  if (m < 1440) return Math.floor(m / 60) + "h";
  if (m < 10080) return Math.floor(m / 1440) + "d";
  return Math.floor(m / 10080) + "w";
}
