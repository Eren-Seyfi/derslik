const clock = new Intl.DateTimeFormat("tr-TR", { hour: "2-digit", minute: "2-digit" });
const day = new Intl.DateTimeFormat("tr-TR", { day: "numeric", month: "long", hour: "2-digit", minute: "2-digit" });
const date = new Intl.DateTimeFormat("tr-TR", { day: "numeric", month: "long", year: "numeric" });

/** "14:32" today, "18 Aralık 14:32" before. */
export function seen(ms: number, now = Date.now()): string {
  const at = new Date(ms);
  return at.toDateString() === new Date(now).toDateString() ? clock.format(at) : day.format(at);
}

/** "19 Aralık 2026". */
export function dated(ms: number): string {
  return date.format(new Date(ms));
}
