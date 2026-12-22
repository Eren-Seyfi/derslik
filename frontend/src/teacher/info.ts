// Versions and updates, as the teacher window words them. No imports from the
// bindings, so that Node runs the tests.

/** Whether version a is newer than b; both "x.y.z". */
export function newer(a: string, b: string): boolean {
  const parse = (v: string) => (/^\d+\.\d+\.\d+$/.test(v) ? v.split(".").map(Number) : undefined);
  const x = parse(a);
  const y = parse(b);
  if (!x || !y) return false;
  for (let i = 0; i < 3; i++) {
    if (x[i] !== y[i]) return x[i]! > y[i]!;
  }
  return false;
}

/** "3 güncel, 2 eski sürümde" for the connected students. */
export function studentSummary(students: Record<string, number | undefined>, own: string): string {
  let current = 0;
  let old = 0;
  for (const [version, n = 0] of Object.entries(students)) {
    if (version === own) current += n;
    else if (newer(own, version)) old += n;
  }
  if (Object.keys(students).length === 0) return "Bağlı öğrenci yok";
  return `${current} güncel, ${old} eski sürümde`;
}

/** The warning shown while a student runs a newer version than this computer. */
export function newerStudent(view: { own: string; newest: string }): string {
  return newer(view.newest, view.own) ? `Bir öğrenci daha yeni sürümde (${view.newest}). Bu bilgisayarı güncelleyin.` : "";
}

/** The line under a tile while its update runs or after it failed. */
export function tileUpdate(u: { state: string; percent: number; reason: string }): string {
  switch (u.state) {
    case "sending":
      return `Güncelleniyor %${u.percent}`;
    case "installing":
      return "Güncelleme kuruluyor";
    case "failed":
      return `Güncelleme başarısız: ${u.reason}`;
  }
  return "";
}

/**
 * Whether the window about a new version is up: until the teacher dismisses
 * it. When it installs by itself, only a failure brings it up.
 */
export function showPrompt(view: { phase: string; auto: boolean } | undefined, dismissed: boolean): boolean {
  if (!view || dismissed) return false;
  if (view.phase === "failed") return true;
  return !view.auto && (view.phase === "available" || view.phase === "downloading");
}
