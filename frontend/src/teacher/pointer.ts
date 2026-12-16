/** Where a picture lies inside a box that shows it whole, centred. */
export interface Box {
  left: number;
  top: number;
  width: number;
  height: number;
}

/** The part of box that a picture of this size covers with object-fit: contain. */
export function pictureArea(box: Box, width: number, height: number): Box {
  const scale = Math.min(box.width / width, box.height / height);
  const w = width * scale;
  const h = height * scale;
  return { left: box.left + (box.width - w) / 2, top: box.top + (box.height - h) / 2, width: w, height: h };
}

/**
 * Turns a window position into 0..1 of the picture. Outside the picture it
 * returns nothing, unless a drag is going on: then it stays at the edge.
 */
export function toRatio(x: number, y: number, area: Box, dragging: boolean): { x: number; y: number } | undefined {
  if (!(area.width > 0 && area.height > 0)) return undefined;
  const rx = (x - area.left) / area.width;
  const ry = (y - area.top) / area.height;
  if (!dragging && (rx < 0 || rx > 1 || ry < 0 || ry > 1)) return undefined;
  const clamp = (v: number) => Math.min(Math.max(v, 0), 1);
  return { x: clamp(rx), y: clamp(ry) };
}

const notch = 120; // what Windows calls one step of the wheel
const maxWheel = 1200;

/** Collects browser scrolling, which comes in pixels, lines or pages. */
export class Wheel {
  #x = 0;
  #y = 0;

  /** Returns whole units to send; the rest waits for the next event. */
  add(event: { deltaX: number; deltaY: number; deltaMode: number }): { dx: number; dy: number } | undefined {
    const unit = event.deltaMode === 1 ? notch / 3 : event.deltaMode === 2 ? notch * 3 : notch / 100;
    this.#x += event.deltaX * unit;
    this.#y -= event.deltaY * unit; // Windows counts up as positive
    const take = (v: number) => Math.min(Math.max(Math.trunc(v), -maxWheel), maxWheel);
    const dx = take(this.#x);
    const dy = take(this.#y);
    if (dx === 0 && dy === 0) return undefined;
    this.#x = dx === Math.trunc(this.#x) ? this.#x - dx : 0;
    this.#y = dy === Math.trunc(this.#y) ? this.#y - dy : 0;
    return { dx: dx + 0, dy: dy + 0 }; // no negative zero
  }
}
