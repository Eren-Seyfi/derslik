// Runs with Node itself: npm test
import assert from "node:assert/strict";
import { test } from "node:test";
import {
  Board, boardHeight, boardWidth, layoutText, moved, pen, pictureSources, placePicture, readBoardFile, toBoard, writeBoardFile, type Item,
} from "./board.ts";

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

test("text is laid out line by line and picked up by its box", () => {
  const measure = (s: string) => s.length * 10;
  assert.deepEqual(layoutText("ab\nabcd", 40, measure), { w: 40, h: 100 });
  assert.deepEqual(layoutText("", 40, measure), { w: 0, h: 50 });
  const b = new Board();
  const t: Item = { kind: "text", x: 100, y: 100, w: 40, h: 100, text: "ab\nabcd", color: "#000000", size: 40 };
  b.add(t);
  assert.equal(b.itemAt(120, 150), t);
  assert.equal(b.itemAt(160, 150), undefined);
  assert.deepEqual(moved(t, 5, 5), { ...t, x: 105, y: 105 });
});

test("a board file brings back every page as it was, without history", () => {
  const b = new Board();
  b.add(line(1));
  b.addPage();
  b.add({ kind: "picture", src: "data:image/png;base64,AAAA", x: 1, y: 2, w: 3, h: 4 });
  b.add({ kind: "text", x: 1, y: 1, w: 10, h: 10, text: "Merhaba", color: "#1f5fbf", size: 40 });
  const pages = readBoardFile(writeBoardFile(b));
  assert.equal(pages.length, 2);
  assert.deepEqual(pages[0]!.items, b.pages[0]!.items);
  assert.deepEqual(pages[1]!.items, b.pages[1]!.items);
  assert.equal(pages[1]!.past.length, 0);
});

test("a board file that is not one of ours is refused", () => {
  const ok = (items: unknown[]) => JSON.stringify({ format: "sinif-tahta", version: 1, pages: [{ items }] });
  for (const bad of [
    "not json",
    JSON.stringify({ format: "other", version: 1, pages: [] }),
    JSON.stringify({ format: "sinif-tahta", version: 1, pages: [] }),
    ok([{ kind: "script" }]),
    ok([{ kind: "stroke", color: "red", width: 3, alpha: 1, points: [1, 2] }]),
    ok([{ kind: "stroke", color: "#000000", width: 3, alpha: 1, points: [1, 2, 3] }]),
    ok([{ kind: "stroke", color: "#000000", width: 3, alpha: 1, points: [1, "2"] }]),
    ok([{ kind: "picture", src: "https://example.com/a.png", x: 0, y: 0, w: 1, h: 1 }]),
    ok([{ kind: "picture", src: "data:text/html;base64,AAAA", x: 0, y: 0, w: 1, h: 1 }]),
    ok([{ kind: "text", x: 0, y: 0, w: 1, h: 1, text: 5, color: "#000000", size: 40 }]),
  ]) {
    assert.throws(() => readBoardFile(bad), bad);
  }
});

test("an opened board replaces an empty one, and is added after one with drawing", () => {
  const b = new Board();
  const file = new Board();
  file.add(line(7));
  file.addPage();
  b.open(readBoardFile(writeBoardFile(file)));
  assert.equal(b.pages.length, 2);
  assert.equal(b.index, 0);
  assert.deepEqual(b.page.items, [line(7)]);
  b.open(readBoardFile(writeBoardFile(file)));
  assert.equal(b.pages.length, 4); // nothing drawn is lost
  assert.equal(b.index, 2);
});

test("a removed page comes back where it was", () => {
  const b = new Board();
  b.add(line(1));
  b.addPage();
  b.add(line(2));
  b.addPage();
  b.go(-1);
  const removed = b.removePage();
  assert.equal(b.pages.length, 2);
  assert.ok(removed);
  b.restorePage(removed);
  assert.equal(b.pages.length, 3);
  assert.equal(b.index, 1);
  assert.deepEqual(b.page.items, [line(2)]);
});

test("a page's pictures are each named once, in order", () => {
  const pic = (src: string): Item => ({ kind: "picture", src, x: 0, y: 0, w: 1, h: 1 });
  assert.deepEqual(pictureSources([pic("data:image/png;base64,A"), line(1), pic("data:image/png;base64,B"), pic("data:image/png;base64,A")]), [
    "data:image/png;base64,A",
    "data:image/png;base64,B",
  ]);
  assert.deepEqual(pictureSources([line(1)]), []);
});
