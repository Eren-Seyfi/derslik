/**
 * Draws pictures on a canvas, one at a time. If newer ones arrive meanwhile,
 * only the newest follows, so a slow window skips pictures and never falls behind.
 */
export class Painter {
  #busy = false;
  #canvas: () => HTMLCanvasElement | undefined;
  #newest: () => number;
  #url: (seq: number) => string;
  #drawn: (seq: number) => void;

  /** newest gives the latest picture's number, or 0 while there is none. */
  constructor(
    canvas: () => HTMLCanvasElement | undefined,
    newest: () => number,
    url: (seq: number) => string,
    drawn: (seq: number) => void,
  ) {
    this.#canvas = canvas;
    this.#newest = newest;
    this.#url = url;
    this.#drawn = drawn;
  }

  async draw(): Promise<void> {
    if (this.#busy) return;
    this.#busy = true;
    try {
      let last = 0;
      for (let seq = this.#newest(); seq !== 0 && seq !== last; seq = this.#newest()) {
        last = seq;
        const response = await fetch(this.#url(seq));
        if (!response.ok) break;
        const picture = await createImageBitmap(await response.blob());
        const canvas = this.#canvas();
        if (!canvas || this.#newest() === 0) {
          picture.close(); // ended while loading
          break;
        }
        if (canvas.width !== picture.width || canvas.height !== picture.height) {
          canvas.width = picture.width;
          canvas.height = picture.height;
        }
        canvas.getContext("2d")!.drawImage(picture, 0, 0);
        picture.close();
        this.#drawn(seq);
      }
    } catch {
      // The next picture tries again.
    } finally {
      this.#busy = false;
    }
  }
}
