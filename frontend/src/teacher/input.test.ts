// Runs with Node itself: npm test
import assert from "node:assert/strict";
import { test } from "node:test";
import { inputEvent, InputQueue, type InputEvent } from "./inputQueue.ts";
import { pictureArea, toRatio, Wheel } from "./pointer.ts";

test("the picture is centred between bars", () => {
  const box = { left: 10, top: 20, width: 1000, height: 1000 };
  for (const [w, h, want] of [
    [1920, 1080, [10, 238.75, 1000, 562.5]],
    [500, 1000, [260, 20, 500, 1000]],
  ] as const) {
    const area = pictureArea(box, w, h);
    [area.left, area.top, area.width, area.height].forEach((v, i) => assert.ok(Math.abs(v - want[i]!) < 1e-6));
  }
});

test("positions become ratios whatever the sizes are", () => {
  for (const [w, h] of [[1920, 1080], [1280, 1024], [3840, 2160]] as const) {
    for (const scale of [1, 1.25, 1.5]) {
      const area = pictureArea({ left: 0, top: 60, width: 1366 / scale, height: 700 / scale }, w, h);
      const at = toRatio(area.left + area.width * 0.25, area.top + area.height * 0.75, area, false)!;
      assert.ok(Math.abs(at.x - 0.25) < 1e-9 && Math.abs(at.y - 0.75) < 1e-9);
    }
  }
});

test("the bars are not part of the screen, but a drag may leave it", () => {
  const area = { left: 100, top: 100, width: 200, height: 100 };
  assert.equal(toRatio(99, 150, area, false), undefined);
  assert.equal(toRatio(150, 201, area, false), undefined);
  assert.deepEqual(toRatio(50, 500, area, true), { x: 0, y: 1 });
  assert.equal(toRatio(0, 0, { left: 0, top: 0, width: 0, height: 0 }, true), undefined);
});

test("the wheel keeps fractions and limits bursts", () => {
  const wheel = new Wheel();
  assert.deepEqual(wheel.add({ deltaX: 0, deltaY: 100, deltaMode: 0 }), { dx: 0, dy: -120 });
  assert.equal(wheel.add({ deltaX: 0, deltaY: 0.5, deltaMode: 0 }), undefined);
  assert.deepEqual(wheel.add({ deltaX: 0, deltaY: 0.5, deltaMode: 0 }), { dx: 0, dy: -1 });
  assert.deepEqual(wheel.add({ deltaX: 3, deltaY: 0, deltaMode: 1 }), { dx: 120, dy: 0 });
  assert.equal(wheel.add({ deltaX: 0, deltaY: -1e6, deltaMode: 0 })!.dy, 1200);
});

test("input stays in order, one call at a time, with moves merged", async () => {
  const sent: InputEvent[][] = [];
  const finish: (() => void)[] = [];
  const queue = new InputQueue((events) => {
    sent.push(events);
    return new Promise<void>((done) => finish.push(done));
  }, assert.fail);
  const settle = () => new Promise((done) => setTimeout(done, 5));

  queue.push(inputEvent("move", { x: 0.1 }));
  queue.push(inputEvent("move", { x: 0.2 }));
  queue.push(inputEvent("move", { x: 0.3 }));
  queue.push(inputEvent("button", { down: true }));
  queue.push(inputEvent("move", { x: 0.4 }));
  queue.push(inputEvent("button", { down: false }));
  queue.ping();
  await settle();
  assert.equal(sent.length, 1, "a second call must wait for the first");
  finish[0]!();
  await settle();
  assert.deepEqual(sent[1]!.map((e) => [e.kind, e.x, e.down]),
    [["move", 0.3, false], ["button", 0, true], ["move", 0.4, false], ["button", 0, false]]);
  finish[1]!();
  await settle();
  queue.ping();
  await settle();
  assert.deepEqual(sent[2], []);
  queue.close();
  finish[2]!();
  queue.push(inputEvent("release"));
  await settle();
  assert.equal(sent.length, 3);
});
