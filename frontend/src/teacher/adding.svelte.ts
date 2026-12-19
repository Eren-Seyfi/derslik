import { AskState, Service, type NearbyDevice } from "../../bindings/derslik/internal/teacher";
import { messageOf } from "../shared/errors";

const refresh = 500;

/** The computers on the network, while one of the "add device" dialogs is open. */
export class Adding {
  devices = $state.raw<NearbyDevice[]>([]);
  error = $state("");

  /** Opens the pairing port; returns what closes it again. */
  open(): () => void {
    let closed = false;
    const look = async () => {
      try {
        const found = await Service.Nearby();
        if (!closed) this.devices = found;
      } catch {
        // The dialog is opening or closing.
      }
    };
    Service.OpenAdding().then(look, (e) => (this.error = messageOf(e)));
    const timer = setInterval(look, refresh);
    return () => {
      closed = true;
      clearInterval(timer);
      void Service.CloseAdding().catch(() => {});
    };
  }

  /** Asks every chosen computer at once; says how many could not be asked. */
  async connectMany(ids: string[]) {
    this.error = "";
    try {
      const failed = await Service.ConnectMany(ids);
      if (failed > 0) this.error = `${failed} bilgisayara istek gönderilemedi: artık ağda görünmüyorlar. Açık olduklarını denetleyip yeniden tarayın.`;
      this.devices = await Service.Nearby();
    } catch (e) {
      this.error = messageOf(e);
    }
  }

  async connect(id: string) {
    this.error = "";
    try {
      await Service.Connect(id);
      this.devices = await Service.Nearby();
    } catch (e) {
      this.error = messageOf(e);
    }
  }
}

/** A request that still needs something from the student's side. */
export const pending = (state: AskState) => state === AskState.AskWaiting || state === AskState.AskApproved;

export function progress(state: AskState): string {
  switch (state) {
    case AskState.AskWaiting:
      return "Öğrenci ekranında onay bekleniyor…";
    case AskState.AskApproved:
      return "Onaylandı, kaydediliyor…";
    case AskState.AskRejected:
      return "Öğrenci ekranında onaylanmadı. Bir süre sonra yeniden sorabilirsiniz.";
    case AskState.AskFailed:
      return "Onaylandı ama kaydedilemedi. Yeniden deneyin.";
    case AskState.AskAdded:
      return "Eklendi.";
    default:
      return "";
  }
}
