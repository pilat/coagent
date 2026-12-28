export function argumentsOf(raw: string): { name: string; text: string }[] | string {
  try {
    const value: unknown = JSON.parse(raw);
    if (!value || typeof value !== "object" || Array.isArray(value)) return raw;
    return Object.entries(value).map(([name, value]) => ({
      name,
      text: typeof value === "string" ? value : JSON.stringify(value, null, 2),
    }));
  } catch {
    return raw;
  }
}
