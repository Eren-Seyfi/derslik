export interface InputEvent {
  kind: "move" | "button" | "wheel" | "key" | "release";
  x: number;
  y: number;
  button: number;
  down: boolean;
  dx: number;
  dy: number;
  code: string;
}

export const inputEvent = (kind: InputEvent["kind"], fields: Partial<InputEvent> = {}): InputEvent => ({
  kind, x: 0, y: 0, button: 0, down: false, dx: 0, dy: 0, code: "", ...fields,
});

const maxBatch = 64;

/**
 * Sends input in order. Calls to Go may overtake each other, so there is only
 * ever one under way; what happens meanwhile goes out together afterwards.
 */
export class InputQueue {
  #waiting: InputEvent[] = [];
  #sending = false;
  #closed = false;
  readonly #send: (events: InputEvent[]) => Promise<unknown>;
  readonly #failed: (error: unknown) => void;

  constructor(send: (events: InputEvent[]) => Promise<unknown>, failed: (error: unknown) => void) {
    this.#send = send;
    this.#failed = failed;
  }

  push(event: InputEvent): void {
    if (this.#closed) return;
    // Only the newest of several moves in a row matters.
    if (event.kind === "move" && this.#waiting.at(-1)?.kind === "move") this.#waiting.pop();
    this.#waiting.push(event);
    void this.#run();
  }

  /** Says "still here" if nothing else is being said. */
  ping(): void {
    if (!this.#sending && !this.#closed) void this.#run(true);
  }

  close(): void {
    this.#closed = true;
    this.#waiting = [];
  }

  async #run(empty = false): Promise<void> {
    if (this.#sending) return;
    this.#sending = true;
    try {
      while (!this.#closed && (empty || this.#waiting.length > 0)) {
        empty = false;
        await this.#send(this.#waiting.splice(0, maxBatch));
      }
    } catch (error) {
      this.#waiting = [];
      if (!this.#closed) this.#failed(error);
    } finally {
      this.#sending = false;
    }
  }
}
