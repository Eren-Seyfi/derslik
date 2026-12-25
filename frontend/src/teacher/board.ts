// The whiteboard: pages of strokes and pictures, with undo. Plain TypeScript,
// so Node runs its tests; the component redraws after each change.

/** The board's own size. The window scales it; students get it as it is. */
export const boardWidth = 1920;
export const boardHeight = 1080;

export type Tool = "pen" | "marker" | "eraser" | "move";

export interface Stroke {
  kind: "stroke";
  color: string;
  width: number;
  alpha: number;
  points: number[]; // x, y, x, y…
}

export interface Picture {
  kind: "picture";
  src: string; // data: URL, so a page needs nothing from disk
  x: number;
  y: number;
  w: number;
  h: number;
}

export type Item = Stroke | Picture;

export interface Page {
  items: readonly Item[];
  past: (readonly Item[])[];
  future: (readonly Item[])[];
}

const historyLimit = 200;

function emptyPage(): Page {
  return { items: [], past: [], future: [] };
}

/** Pages, the open one and its history. Items are never changed in place. */
export class Board {
  pages: Page[] = [emptyPage()];
  index = 0;

  get page(): Page {
    return this.pages[this.index]!;
  }

  /** Makes items the page's content, as one step to undo. */
  commit(items: readonly Item[]): void {
    const page = this.page;
    page.past.push(page.items);
    if (page.past.length > historyLimit) page.past.shift();
    page.items = items;
    page.future = [];
  }

  add(item: Item): void {
    this.commit([...this.page.items, item]);
  }

  /** Replaces one item, as a move or a resize does. */
  replace(old: Item, next: Item): void {
    this.commit(this.page.items.map((it) => (it === old ? next : it)));
  }

  remove(item: Item): void {
    this.commit(this.page.items.filter((it) => it !== item));
  }

  clear(): void {
    if (this.page.items.length > 0) this.commit([]);
  }

  get canUndo(): boolean {
    return this.page.past.length > 0;
  }

  get canRedo(): boolean {
    return this.page.future.length > 0;
  }

  undo(): void {
    const page = this.page;
    const prev = page.past.pop();
    if (prev === undefined) return;
    page.future.push(page.items);
    page.items = prev;
  }

  redo(): void {
    const page = this.page;
    const next = page.future.pop();
    if (next === undefined) return;
    page.past.push(page.items);
    page.items = next;
  }

  /** Adds an empty page after the open one and opens it. */
  addPage(): void {
    this.pages.splice(this.index + 1, 0, emptyPage());
    this.index++;
  }

  /** Removes the open page; the last one left is only emptied. */
  removePage(): void {
    if (this.pages.length === 1) {
      this.clear();
      return;
    }
    this.pages.splice(this.index, 1);
    this.index = Math.min(this.index, this.pages.length - 1);
  }

  go(step: number): void {
    this.index = Math.max(0, Math.min(this.pages.length - 1, this.index + step));
  }

  /** The topmost item the move tool picks up at a point. Eraser marks are skipped. */
  itemAt(x: number, y: number): Item | undefined {
    for (let i = this.page.items.length - 1; i >= 0; i--) {
      const it = this.page.items[i]!;
      if (it.kind === "picture" ? inside(it, x, y) : !isEraser(it) && near(it, x, y)) return it;
    }
    return undefined;
  }
}

function inside(p: Picture, x: number, y: number): boolean {
  return x >= p.x && x <= p.x + p.w && y >= p.y && y <= p.y + p.h;
}

/** How far from a line, beyond its own width, a press still picks it up. */
const reach = 6;

/** Whether a point is on a stroke: within half its width, and a little more, of a segment. */
function near(s: Stroke, x: number, y: number): boolean {
  const limit = s.width / 2 + reach;
  const p = s.points;
  if (p.length === 2) return Math.hypot(x - p[0]!, y - p[1]!) <= limit;
  for (let i = 0; i + 3 < p.length; i += 2) {
    if (toSegment(x, y, p[i]!, p[i + 1]!, p[i + 2]!, p[i + 3]!) <= limit) return true;
  }
  return false;
}

function toSegment(x: number, y: number, ax: number, ay: number, bx: number, by: number): number {
  const dx = bx - ax;
  const dy = by - ay;
  const len = dx * dx + dy * dy;
  const t = len === 0 ? 0 : Math.max(0, Math.min(1, ((x - ax) * dx + (y - ay) * dy) / len));
  return Math.hypot(x - (ax + t * dx), y - (ay + t * dy));
}

const eraserColor = "#ffffff";

function isEraser(s: Stroke): boolean {
  return s.color === eraserColor;
}

/** The item shifted by dx, dy, as a new item. */
export function moved(it: Item, dx: number, dy: number): Item {
  if (it.kind === "picture") return { ...it, x: it.x + dx, y: it.y + dy };
  return { ...it, points: it.points.map((v, i) => v + (i % 2 === 0 ? dx : dy)) };
}

/** What each tool draws with. */
export function pen(tool: Tool, color: string, width: number): Omit<Stroke, "points" | "kind"> {
  switch (tool) {
    case "marker":
      return { color, width: width * 4, alpha: 0.35 };
    case "eraser":
      return { color: eraserColor, width: width * 6, alpha: 1 };
    default:
      return { color, width, alpha: 1 };
  }
}

/** Where a picture of w × h goes when inserted: centred, at most 60% of the board. */
export function placePicture(w: number, h: number): { x: number; y: number; w: number; h: number } {
  const scale = Math.min(1, (boardWidth * 0.6) / w, (boardHeight * 0.6) / h);
  const pw = Math.round(w * scale);
  const ph = Math.round(h * scale);
  return { x: Math.round((boardWidth - pw) / 2), y: Math.round((boardHeight - ph) / 2), w: pw, h: ph };
}

/** Maps a point in the shown canvas to the board. */
export function toBoard(box: { left: number; top: number; width: number; height: number }, clientX: number, clientY: number) {
  return {
    x: ((clientX - box.left) * boardWidth) / box.width,
    y: ((clientY - box.top) * boardHeight) / box.height,
  };
}

/** Draws a page. Pictures not yet loaded are skipped; loading them redraws. */
export function render(
  ctx: CanvasRenderingContext2D,
  items: readonly Item[],
  images: Map<string, HTMLImageElement>,
  live?: Stroke,
): void {
  ctx.save();
  ctx.globalAlpha = 1;
  ctx.fillStyle = "#ffffff";
  ctx.fillRect(0, 0, boardWidth, boardHeight);
  for (const it of items) draw(ctx, it, images);
  if (live) draw(ctx, live, images);
  ctx.restore();
}

function draw(ctx: CanvasRenderingContext2D, it: Item, images: Map<string, HTMLImageElement>): void {
  if (it.kind === "picture") {
    const img = images.get(it.src);
    if (img?.complete) {
      ctx.globalAlpha = 1;
      ctx.drawImage(img, it.x, it.y, it.w, it.h);
    }
    return;
  }
  const p = it.points;
  ctx.globalAlpha = it.alpha;
  ctx.strokeStyle = it.color;
  ctx.fillStyle = it.color;
  ctx.lineWidth = it.width;
  ctx.lineCap = "round";
  ctx.lineJoin = "round";
  if (p.length === 2) {
    ctx.beginPath();
    ctx.arc(p[0]!, p[1]!, it.width / 2, 0, Math.PI * 2);
    ctx.fill();
    return;
  }
  // Through the midpoints, so the line is smooth rather than a polygon.
  ctx.beginPath();
  ctx.moveTo(p[0]!, p[1]!);
  for (let i = 2; i < p.length - 2; i += 2) {
    const mx = (p[i]! + p[i + 2]!) / 2;
    const my = (p[i + 1]! + p[i + 3]!) / 2;
    ctx.quadraticCurveTo(p[i]!, p[i + 1]!, mx, my);
  }
  ctx.lineTo(p[p.length - 2]!, p[p.length - 1]!);
  ctx.stroke();
}

/** The one board of this window: closing the board view keeps it. */
export const board = new Board();
