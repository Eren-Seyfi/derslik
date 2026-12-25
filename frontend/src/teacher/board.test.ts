// Runs with Node itself: npm test
import assert from "node:assert/strict";
import { test } from "node:test";
import { Board, boardHeight, boardWidth, moved, pen, placePicture, toBoard, type Item } from "./board.ts";

const line = (n: number): Item => ({ kind: "stroke", color: "#000", width: 3, alpha: 1, points: [n, n, n + 1, n + 1] });

test("undo and redo step through what was drawn", () => {
  const b = new Board();
  const [a, c] = [line(1), line(2)];
  b.add(a);
  b.add(c);
  b.undo();
  assert.deepEqual(b.page.items, [a]);
  b.redo();
  assert.deepEqual(b.page.items, [a, c]);
  b.clear();
  assert.equal(b.page.items.length, 0);
  b.undo();
  assert.deepEqual(b.page.items, [a, c]);
  b.undo();
  b.add(line(3)); // a new step drops what could be redone
  assert.equal(b.canRedo, false);
});

test("each page keeps its own drawing and history", () => {
  const b = new Board();
  b.add(line(1));
  b.addPage();
  assert.equal(b.index, 1);
  assert.equal(b.page.items.length, 0);
  assert.equal(b.canUndo, false);
  b.add(line(2));
  b.go(-1);
  assert.equal(b.page.items.length, 1);
  b.go(-5);
  assert.equal(b.index, 0);
  b.go(5);
  assert.equal(b.index, 1);
  b.removePage();
  assert.equal(b.pages.length, 1);
  b.removePage(); // the last page is only emptied
  assert.equal(b.pages.length, 1);
  assert.equal(b.page.items.length, 0);
});

test("a moved picture is a new item that undo takes back", () => {
  const b = new Board();
  const pic: Item = { kind: "picture", src: "data:,", x: 10, y: 10, w: 100, h: 50 };
  b.add(line(1));
  b.add(pic);
  assert.equal(b.itemAt(50, 30), pic);
  assert.equal(b.itemAt(200, 30), undefined);
  const moved = { ...pic, x: 300 };
  b.replace(pic, moved);
  assert.equal(b.itemAt(350, 30), moved);
  b.undo();
  assert.equal(b.itemAt(50, 30), pic);
});

test("pictures are placed in the middle, at most 60% of the board", () => {
  const big = placePicture(4000, 3000);
  assert.ok(big.w <= boardWidth * 0.6 && big.h <= boardHeight * 0.6);
  assert.equal(Math.round(big.x + big.w / 2), boardWidth / 2);
  assert.deepEqual(placePicture(200, 100), { x: 860, y: 490, w: 200, h: 100 });
});

test("points on the shown canvas map to the board", () => {
  const box = { left: 100, top: 50, width: 960, height: 540 };
  assert.deepEqual(toBoard(box, 100, 50), { x: 0, y: 0 });
  assert.deepEqual(toBoard(box, 1060, 590), { x: boardWidth, y: boardHeight });
});

test("the move tool finds the topmost stroke or picture under the pointer", () => {
  const b = new Board();
  const thin: Item = { kind: "stroke", color: "#000", width: 4, alpha: 1, points: [100, 100, 300, 100] };
  const dot: Item = { kind: "stroke", color: "#000", width: 10, alpha: 1, points: [500, 500] };
  const pic: Item = { kind: "picture", src: "data:,", x: 250, y: 50, w: 100, h: 100 };
  b.add(thin);
  b.add(dot);
  assert.equal(b.itemAt(200, 103), thin); // near the line, within its width and a little more
  assert.equal(b.itemAt(200, 130), undefined);
  assert.equal(b.itemAt(320, 100), undefined); // past its end
  assert.equal(b.itemAt(506, 500), dot);
  b.add(pic);
  assert.equal(b.itemAt(280, 100), pic); // the picture is on top of the line
  assert.equal(b.itemAt(200, 100), thin);
  // What the eraser drew is not something to pick up.
  b.add({ kind: "stroke", ...pen("eraser", "#000", 6), points: [150, 100, 160, 100] });
  assert.equal(b.itemAt(155, 100), thin);
});

test("a moved stroke shifts every point, as one step undo takes back", () => {
  const b = new Board();
  const s: Item = { kind: "stroke", color: "#000", width: 3, alpha: 1, points: [1, 2, 3, 4] };
  b.add(s);
  const next = moved(s, 10, -1);
  assert.deepEqual(next, { ...s, points: [11, 1, 13, 3] });
  assert.deepEqual(s.points, [1, 2, 3, 4]); // the old one is left as it was
  b.replace(s, next);
  assert.equal(b.itemAt(12, 2), next);
  b.undo();
  assert.equal(b.itemAt(2, 3), s);
  const pic: Item = { kind: "picture", src: "data:,", x: 10, y: 10, w: 5, h: 5 };
  assert.deepEqual(moved(pic, 5, 5), { ...pic, x: 15, y: 15 });
});
