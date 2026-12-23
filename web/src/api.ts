import type {
  ActionRecord,
  AudioChannel,
  AutomationRule,
  DocMeta,
  RuleExecution,
  SceneItem,
  ScreenshotSource,
  StudioOverview,
} from "./types";

async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    ...init,
    headers: {
      "Content-Type": "application/json",
      ...(init?.headers ?? {}),
    },
  });
  if (!res.ok) {
    const body = await res.text();
    throw new Error(body || `HTTP ${res.status}`);
  }
  return res.json() as Promise<T>;
}

export const api = {
  overview: () => apiFetch<StudioOverview>("/api/v1/status"),
  scenes: (instance: string) =>
    apiFetch<{ scenes: SceneItem[]; studio_mode: boolean; current_program: string; current_preview: string }>(
      `/api/v1/scenes?instance=${encodeURIComponent(instance)}`,
    ),
  audio: (instance: string) =>
    apiFetch<{ inputs: AudioChannel[] }>(`/api/v1/audio?instance=${encodeURIComponent(instance)}`),
  automation: () =>
    apiFetch<{ rules: AutomationRule[]; executions: RuleExecution[] }>("/api/v1/automation"),
  screenshots: (instance: string) =>
    apiFetch<{ sources: ScreenshotSource[] }>(
      `/api/v1/screenshots?instance=${encodeURIComponent(instance)}`,
    ),
  history: (limit = 50) =>
    apiFetch<{ actions: ActionRecord[]; stats: Record<string, unknown> }>(
      `/api/v1/history?limit=${limit}`,
    ),
  docsList: () => apiFetch<{ docs: DocMeta[] }>("/api/v1/docs"),
  docHTML: (name: string) =>
    apiFetch<{ name: string; title: string; html: string }>(`/api/v1/docs/${encodeURIComponent(name)}`),
  action: (payload: Record<string, unknown>) =>
    apiFetch<{ ok: boolean; message?: string }>("/api/v1/actions", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
};

export function sliderToDb(percent: number): number {
  if (percent <= 0) return -100;
  if (percent >= 100) return 0;
  const db = 30 * Math.log10(percent / 100);
  return Math.round(db * 2) / 2;
}

export function dbToSlider(db: number): number {
  if (!Number.isFinite(db) || db <= -60) return 0;
  if (db >= 0) return 100;
  return Math.round(Math.pow(10, db / 30) * 1000) / 10;
}
