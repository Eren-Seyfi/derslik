// Runs with Node itself: npm test
import assert from "node:assert/strict";
import { test } from "node:test";
import { newer, newerStudent, showPrompt, studentSummary, tileUpdate } from "./info.ts";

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
  const v = (phase: string, auto = false) => ({ phase, auto });
  assert.equal(showPrompt(undefined, false), false);
  assert.equal(showPrompt(v(""), false), false);
  assert.equal(showPrompt(v("available"), false), true);
  assert.equal(showPrompt(v("available"), true), false);
  assert.equal(showPrompt(v("available", true), false), false);
  assert.equal(showPrompt(v("downloading"), false), true);
  assert.equal(showPrompt(v("failed"), false), true);
  assert.equal(showPrompt(v("installing"), false), false);
  assert.equal(showPrompt(v("failed", true), false), true);
  assert.equal(showPrompt(v("downloading", true), false), false);
});
