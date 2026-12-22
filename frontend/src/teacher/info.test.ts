// Runs with Node itself: npm test
import assert from "node:assert/strict";
import { test } from "node:test";
import { checkLines, computerError, newer, newerStudent, showPrompt, studentSummary, tileUpdate } from "./info.ts";
import { seen } from "./when.ts";

test("versions compare by number", () => {
  assert.equal(newer("0.10.0", "0.9.4"), true);
  assert.equal(newer("0.9.4", "0.10.0"), false);
  assert.equal(newer("1.0.0", "1.0.0"), false);
  assert.equal(newer("", "0.9.4"), false);
  assert.equal(newer("bozuk", "0.9.4"), false);
});

test("students are counted against this computer", () => {
  assert.equal(studentSummary({ "0.10.0": 3, "0.9.4": 2 }, "0.10.0"), "3 güncel, 2 eski sürümde");
  assert.equal(studentSummary({ "0.10.0": 4 }, "0.10.0"), "4 güncel, 0 eski sürümde");
  assert.equal(studentSummary({}, "0.10.0"), "Bağlı öğrenci yok");
  // A newer student is neither: it is shown in the warning.
  assert.equal(studentSummary({ "0.11.0": 1, "0.9.4": 1 }, "0.10.0"), "0 güncel, 1 eski sürümde");
});

test("a newer student warns the teacher", () => {
  assert.equal(newerStudent({ own: "0.10.0", newest: "0.11.0" }),
    "Bir öğrenci daha yeni sürümde (0.11.0). Bu bilgisayarı güncelleyin.");
  assert.equal(newerStudent({ own: "0.10.0", newest: "" }), "");
  assert.equal(newerStudent({ own: "0.10.0", newest: "0.10.0" }), "");
});

test("a tile tells how its update goes", () => {
  assert.equal(tileUpdate({ state: "sending", percent: 42, reason: "" }), "Güncelleniyor %42");
  assert.equal(tileUpdate({ state: "installing", percent: 100, reason: "" }), "Güncelleme kuruluyor");
  assert.equal(tileUpdate({ state: "failed", percent: 0, reason: "Disk dolu" }), "Güncelleme başarısız: Disk dolu");
  assert.equal(tileUpdate({ state: "", percent: 0, reason: "" }), "");
});

test("the new-version window shows until dismissed; in the automatic mode only a failure", () => {
  const v = (phase: string, auto = false) => ({ phase, auto, latest: "0.12.0" });
  assert.equal(showPrompt(undefined, ""), false);
  assert.equal(showPrompt(v(""), ""), false);
  assert.equal(showPrompt(v("available"), ""), true);
  assert.equal(showPrompt(v("available", true), ""), false);
  assert.equal(showPrompt(v("downloading"), ""), true);
  assert.equal(showPrompt(v("failed"), ""), true);
  assert.equal(showPrompt(v("installing"), ""), false);
  assert.equal(showPrompt(v("failed", true), ""), true);
  assert.equal(showPrompt(v("downloading", true), ""), false);
});

test("a dismissed window stays closed only for that version", () => {
  const v = (phase: string) => ({ phase, auto: false, latest: "0.12.0" });
  assert.equal(showPrompt(v("available"), "0.12.0"), false);
  assert.equal(showPrompt(v("available"), "0.11.2"), true);
  assert.equal(showPrompt(v("failed"), "0.12.0"), false);
});

test("this computer shows one error", () => {
  const v = (phase: string, error: string, lastFailure: string) => ({ phase, error, lastFailure });
  assert.equal(computerError(v("failed", "disk dolu", "")), "disk dolu");
  assert.equal(computerError(v("failed", "disk dolu", "eski")), "disk dolu");
  assert.equal(computerError(v("", "", "x")), "Son güncelleme başarısız: x");
  assert.equal(computerError(v("", "", "")), "");
  assert.equal(computerError(undefined), "");
});

test("the times of checks and of the last update", () => {
  const now = new Date(2026, 11, 22, 15, 0).getTime();
  const at = new Date(2026, 11, 22, 9, 5).getTime();
  const next = at + 6 * 3600_000;
  const updated = new Date(2026, 11, 20, 10, 0).getTime();
  const v = { checks: true, checkedAt: at, nextCheck: next, checkError: "", updatedAt: updated };
  assert.deepEqual(checkLines({ ...v, checks: false, checkedAt: 0, nextCheck: 0 }, now),
    [`Son güncelleme: ${seen(updated, now)}`, "Güncelleme kontrolü bu sürümde kapalı"]);
  assert.deepEqual(checkLines({ ...v, checkedAt: 0, nextCheck: 0, updatedAt: 0 }, now), ["Henüz kontrol edilmedi"]);
  assert.deepEqual(checkLines(v, now),
    [`Son güncelleme: ${seen(updated, now)}`, `Son kontrol: ${seen(at, now)}`, `Sonraki kontrol: ${seen(next, now)}`]);
  assert.deepEqual(checkLines({ ...v, checkError: "GitHub'a ulaşılamadı", updatedAt: 0 }, now),
    [`Son kontrol: ${seen(at, now)} (GitHub'a ulaşılamadı)`, `Sonraki kontrol: ${seen(next, now)}`]);
  assert.equal(seen(at, now), "09:05");
});
