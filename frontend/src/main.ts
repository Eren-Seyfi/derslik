import { mount, type Component } from "svelte";
import "./shared/app.css";

// Each window loads only its own view.
const views: Record<string, () => Promise<{ default: Component }>> = {
  teacher: () => import("./teacher/TeacherApp.svelte"),
  pair: () => import("./pair/PairApp.svelte"),
  indicator: () => import("./student/Indicator.svelte"),
  broadcast: () => import("./student/Broadcast.svelte"),
  lock: () => import("./student/Lock.svelte"),
  files: () => import("./student/Files.svelte"),
  info: () => import("./student/Info.svelte"),
  chat: () => import("./student/Chat.svelte"),
};

const load = views[new URLSearchParams(location.search).get("view") ?? ""];
if (load) {
  const { default: View } = await load();
  mount(View, { target: document.getElementById("app")! });
}
