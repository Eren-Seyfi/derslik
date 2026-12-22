import { Events } from "@wailsio/runtime";
import { Service, type OnlineView, type State, type UpdateView } from "../../bindings/derslik/internal/teacher";
import { messageOf } from "../shared/errors";

/** What the teacher window knows. Go owns the truth; this is its latest copy. */
export class Classroom {
  state = $state.raw<State>();
  /** Versions, for the information dialog and the warning strip. */
  update = $state.raw<UpdateView>();
  /** A new version from GitHub; known before the password too. */
  online = $state.raw<OnlineView>();
  error = $state("");
  /** Newest picture number per device. */
  pictures = $state<Record<string, number>>({});
  /** When the running lesson started, on this page's clock. */
  lessonStart = 0;

  #loading = false;
  #again = false;

  /** Starts listening; returns the function that stops. */
  connect(): () => void {
    const off = [
      Events.On("teacher:state", () => void this.refresh()),
      Events.On("teacher:frame", (e: { data: { id: string; seq: number } }) => {
        this.pictures[e.data.id] = e.data.seq;
      }),
    ];
    void this.refresh();
    return () => off.forEach((stop) => stop());
  }

  /** Many devices can change at once; overlapping calls become one more fetch. */
  async refresh(): Promise<void> {
    if (this.#loading) {
      this.#again = true;
      return;
    }
    this.#loading = true;
    try {
      do {
        this.#again = false;
        const next = await Service.State();
        this.lessonStart = Date.now() - next.lessonSeconds * 1000;
        for (const d of next.devices) this.pictures[d.id] = d.seq;
        this.state = next;
        this.online = await Service.OnlineView();
        if (next.phase === "open") this.update = await Service.UpdateView();
      } while (this.#again);
    } catch (e) {
      this.error = messageOf(e);
    } finally {
      this.#loading = false;
    }
  }

  /** Runs a command and shows its error in the window. */
  async run(command: () => Promise<unknown>): Promise<boolean> {
    this.error = "";
    try {
      await command();
      return true;
    } catch (e) {
      this.error = messageOf(e);
      return false;
    } finally {
      await this.refresh();
    }
  }
}
