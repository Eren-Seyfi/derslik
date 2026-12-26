// The whiteboard: pages of strokes and pictures, with undo. Plain TypeScript,
// so Node runs its tests; the component redraws after each change.

/** The board's own size. The window scales it; students get it as it is. */
export const boardWidth = 1920;
export const boardHeight = 1080;

export type Tool = "pen" | "marker" | "eraser" | "text" | "move";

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

export interface Text {
  kind: "text";
  x: number; // top left
  y: number;
  w: number; // measured when written
  h: number;
  text: string;
  color: string;
  size: number; // font size on the board
  angle?: number; // degrees about its middle, clockwise; none is 0
}

export type Item = Stroke | Picture | Text;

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

  /** Removes the open page and returns it to restore; the last one left is only emptied, which undo takes back. */
  removePage(): { page: Page; at: number } | undefined {
    if (this.pages.length === 1) {
      this.clear();
      return undefined;
    }
    const at = this.index;
    const [page] = this.pages.splice(at, 1);
    this.index = Math.min(at, this.pages.length - 1);
    return { page: page!, at };
  }

  /** Puts a removed page back where it was, and opens it. */
  restorePage(r: { page: Page; at: number }): void {
    const at = Math.min(r.at, this.pages.length);
    this.pages.splice(at, 0, r.page);
    this.index = at;
  }

  /** Opens saved pages: in place of an empty board, else after the last page. */
  open(pages: Page[]): void {
    const empty = this.pages.every((p) => p.items.length === 0 && p.past.length === 0);
    if (empty) {
      this.pages = pages;
      this.index = 0;
    } else {
      this.index = this.pages.length;
      this.pages.push(...pages);
    }
  }

  go(step: number): void {
    this.index = Math.max(0, Math.min(this.pages.length - 1, this.index + step));
  }

  /** The topmost item the move tool picks up at a point. Eraser marks are skipped. */
  itemAt(x: number, y: number): Item | undefined {
    for (let i = this.page.items.length - 1; i >= 0; i--) {
      const it = this.page.items[i]!;
      if (it.kind === "stroke" ? !isEraser(it) && near(it, x, y) : inside(it, x, y)) return it;
    }
    return undefined;
  }
}

function inside(p: Picture | Text, x: number, y: number): boolean {
  if (p.kind === "text" && p.angle) {
    // Turn the point back the other way about the middle.
    const cx = p.x + p.w / 2;
    const cy = p.y + p.h / 2;
    const a = (-p.angle * Math.PI) / 180;
    const dx = x - cx;
    const dy = y - cy;
    x = cx + dx * Math.cos(a) - dy * Math.sin(a);
    y = cy + dx * Math.sin(a) + dy * Math.cos(a);
  }
  return x >= p.x && x <= p.x + p.w && y >= p.y && y <= p.y + p.h;
}

/** The box an item takes before it is turned; a stroke's holds half its width. */
export function bounds(it: Item): { x: number; y: number; w: number; h: number } {
  if (it.kind !== "stroke") return { x: it.x, y: it.y, w: it.w, h: it.h };
  const xs = it.points.filter((_, i) => i % 2 === 0);
  const ys = it.points.filter((_, i) => i % 2 === 1);
  const r = it.width / 2;
  const x = Math.min(...xs) - r;
  const y = Math.min(...ys) - r;
  return { x, y, w: Math.max(...xs) + r - x, h: Math.max(...ys) + r - y };
}

export const minTextSize = 12;
export const maxTextSize = 400;

/** Text at another font size, measured again, its middle where it was. */
export function resizeText(t: Text, size: number, measure: (line: string, size: number) => number): Text {
  size = Math.round(Math.min(maxTextSize, Math.max(minTextSize, size)));
  const box = layoutText(t.text, size, (l) => measure(l, size));
  return { ...t, size, ...box, x: t.x + (t.w - box.w) / 2, y: t.y + (t.h - box.h) / 2 };
}

/** Folds an angle into -180..180. */
function fold(a: number): number {
  const r = ((((a + 180) % 360) + 360) % 360) - 180;
  return r === -180 ? 180 : r;
}

export function rotated(t: Text, angle: number): Text {
  return { ...t, angle: fold(angle) };
}

export function snapAngle(a: number, step = 15): number {
  return fold(Math.round(a / step) * step);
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
  if (it.kind === "stroke") return { ...it, points: it.points.map((v, i) => v + (i % 2 === 0 ? dx : dy)) };
  return { ...it, x: it.x + dx, y: it.y + dy };
}

/** Lines of text sit this far apart, in font sizes. */
export const lineHeight = 1.25;

export function textFont(size: number): string {
  return `600 ${size}px "Segoe UI", system-ui, sans-serif`;
}

/** The box text takes, given how wide a line is drawn. */
export function layoutText(text: string, size: number, measure: (line: string) => number): { w: number; h: number } {
  const lines = text.split("\n");
  return { w: Math.ceil(Math.max(...lines.map(measure))), h: Math.ceil(lines.length * size * lineHeight) };
}

// A saved board: every page's items, without history.
const fileFormat = "sinif-tahta";
const fileVersion = 1;
export const boardFileExtension = ".siniftahta";
const maxPages = 500;
const maxItems = 20000;
const maxPoints = 200000;
const maxText = 5000;

export function writeBoardFile(b: Board): string {
  return JSON.stringify({ format: fileFormat, version: fileVersion, pages: b.pages.map((p) => ({ items: p.items })) });
}

/** Reads a saved board; anything that is not exactly one throws. */
export function readBoardFile(text: string): Page[] {
  let data: unknown;
  try {
    data = JSON.parse(text);
  } catch {
    throw new Error("Bu bir tahta dosyası değil.");
  }
  const d = data as { format?: unknown; version?: unknown; pages?: unknown };
  if (d?.format !== fileFormat || d.version !== fileVersion) throw new Error("Bu bir tahta dosyası değil.");
  if (!Array.isArray(d.pages) || d.pages.length === 0 || d.pages.length > maxPages) throw new Error("Tahta dosyası bozuk.");
  return d.pages.map((p: unknown) => {
    const items = (p as { items?: unknown })?.items;
    if (!Array.isArray(items) || items.length > maxItems) throw new Error("Tahta dosyası bozuk.");
    return { items: items.map(readItem), past: [], future: [] };
  });
}

const colorPattern = /^#([0-9a-f]{3}|[0-9a-f]{6})$/i;

export function isColor(s: string): boolean {
  return colorPattern.test(s);
}
// Only pictures the board itself makes: the file cannot point anywhere.
const picturePattern = /^data:image\/(png|jpeg|gif|webp|bmp);base64,[A-Za-z0-9+/]*={0,2}$/;

function num(v: unknown, lo = -1e5, hi = 1e5): number {
  if (typeof v !== "number" || !Number.isFinite(v) || v < lo || v > hi) throw new Error("Tahta dosyası bozuk.");
  return v;
}

function readItem(v: unknown): Item {
  const it = v as Record<string, unknown>;
  const color = () => {
    if (typeof it.color !== "string" || !colorPattern.test(it.color)) throw new Error("Tahta dosyası bozuk.");
    return it.color;
  };
  switch (it?.kind) {
    case "stroke": {
      const p = it.points;
      if (!Array.isArray(p) || p.length < 2 || p.length % 2 !== 0 || p.length > maxPoints) throw new Error("Tahta dosyası bozuk.");
      return { kind: "stroke", color: color(), width: num(it.width, 0.1, 500), alpha: num(it.alpha, 0, 1), points: p.map((x) => num(x)) };
    }
    case "picture":
      if (typeof it.src !== "string" || !picturePattern.test(it.src)) throw new Error("Tahta dosyası bozuk.");
      return { kind: "picture", src: it.src, x: num(it.x), y: num(it.y), w: num(it.w, 1), h: num(it.h, 1) };
    case "text":
      if (typeof it.text !== "string" || it.text.length > maxText) throw new Error("Tahta dosyası bozuk.");
      return {
        kind: "text", text: it.text, color: color(), size: num(it.size, 4, 400), x: num(it.x), y: num(it.y), w: num(it.w, 0), h: num(it.h, 0),
        ...(it.angle === undefined ? {} : { angle: num(it.angle, -180, 180) }),
      };
  }
  throw new Error("Tahta dosyası bozuk.");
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
/** The pictures a page shows, each once, so they can be loaded before it is drawn. */
export function pictureSources(items: readonly Item[]): string[] {
  return [...new Set(items.flatMap((it) => (it.kind === "picture" ? [it.src] : [])))];
}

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
  if (it.kind === "text") {
    ctx.globalAlpha = 1;
    ctx.fillStyle = it.color;
    ctx.font = textFont(it.size);
    ctx.textBaseline = "top";
    ctx.save();
    if (it.angle) {
      ctx.translate(it.x + it.w / 2, it.y + it.h / 2);
      ctx.rotate((it.angle * Math.PI) / 180);
      ctx.translate(-(it.x + it.w / 2), -(it.y + it.h / 2));
    }
    it.text.split("\n").forEach((line, i) => ctx.fillText(line, it.x, it.y + i * it.size * lineHeight));
    ctx.restore();
    return;
  }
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
