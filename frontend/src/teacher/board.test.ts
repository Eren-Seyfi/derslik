// Runs with Node itself: npm test
import assert from "node:assert/strict";
import { test } from "node:test";
import { Board, boardHeight, boardWidth, placePicture, toBoard, type Item } from "./board.ts";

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
  assert.equal(b.pictureAt(50, 30), pic);
  assert.equal(b.pictureAt(200, 30), undefined);
  const moved = { ...pic, x: 300 };
  b.replace(pic, moved);
  assert.equal(b.pictureAt(350, 30), moved);
  b.undo();
  assert.equal(b.pictureAt(50, 30), pic);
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
