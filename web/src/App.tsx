import React, { useCallback, useEffect, useState } from "react";
import { Activity, BookOpen, Cpu, Gauge, Radio, Circle, Video } from "lucide-react";
import { api } from "./api";
import { AudioMixer } from "./components/AudioMixer";
import { AutomationPanel } from "./components/AutomationPanel";
import { SceneGrid } from "./components/SceneGrid";
import { StudioHeader, type TabKey } from "./components/StudioHeader";
import { VisualMonitor } from "./components/VisualMonitor";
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

export const App: React.FC = () => {
  const [overview, setOverview] = useState<StudioOverview | null>(null);
  const [selectedInstance, setSelectedInstance] = useState("default");
  const [activeTab, setActiveTab] = useState<TabKey>("control");
  const [sseConnected, setSseConnected] = useState(false);

  const [scenes, setScenes] = useState<SceneItem[]>([]);
  const [studioMode, setStudioMode] = useState(false);
  const [audioInputs, setAudioInputs] = useState<AudioChannel[]>([]);
  const [rules, setRules] = useState<AutomationRule[]>([]);
  const [executions, setExecutions] = useState<RuleExecution[]>([]);
  const [screenshots, setScreenshots] = useState<ScreenshotSource[]>([]);
  const [history, setHistory] = useState<ActionRecord[]>([]);
  const [docs, setDocs] = useState<DocMeta[]>([]);
  const [activeDoc, setActiveDoc] = useState<{ title: string; html: string } | null>(null);
  const [toast, setToast] = useState<string | null>(null);

  const showToast = (msg: string) => {
    setToast(msg);
    setTimeout(() => setToast((cur) => (cur === msg ? null : cur)), 3200);
  };

  const refreshAll = useCallback(async (inst: string) => {
    try {
      const ov = await api.overview();
      setOverview(ov);
      const target = inst || ov.default_instance || "default";
      const [sc, au, autoData, sh, hist] = await Promise.all([
        api.scenes(target).catch(() => ({ scenes: [], studio_mode: false, current_program: "", current_preview: "" })),
        api.audio(target).catch(() => ({ inputs: [] })),
        api.automation().catch(() => ({ rules: [], executions: [] })),
        api.screenshots(target).catch(() => ({ sources: [] })),
        api.history(40).catch(() => ({ actions: [], stats: {} })),
      ]);
      setScenes(sc.scenes);
      setStudioMode(sc.studio_mode);
      setAudioInputs(au.inputs);
      setRules(autoData.rules);
      setExecutions(autoData.executions);
      setScreenshots(sh.sources);
      setHistory(hist.actions);
    } catch (e) {
      showToast(`Refresh failed: ${(e as Error).message}`);
    }
  }, []);

  useEffect(() => {
    void refreshAll(selectedInstance);
    void api.docsList().then((d) => setDocs(d.docs)).catch(() => {});
  }, [selectedInstance, refreshAll]);

  // Real-time Server-Sent Events subscription (replaces legacy 3s HTML polling).
  useEffect(() => {
    const es = new EventSource("/api/v1/events");
    es.onopen = () => setSseConnected(true);
    es.onerror = () => setSseConnected(false);
    es.onmessage = () => {
      void refreshAll(selectedInstance);
    };
    return () => es.close();
  }, [selectedInstance, refreshAll]);

  const currentOBS =
    overview?.instances.find((i) => i.instance === selectedInstance) ?? overview?.instances[0];

  const runAction = async (payload: Record<string, unknown>, label: string) => {
    try {
      await api.action({ instance: selectedInstance, ...payload });
      showToast(label);
      void refreshAll(selectedInstance);
    } catch (e) {
      showToast(`Error: ${(e as Error).message}`);
    }
  };

  return (
    <div className="min-h-screen bg-[#0b0f17] text-[#e6edf3] flex flex-col">
      <StudioHeader
        version={overview?.version ?? "2.0.0"}
        instances={overview?.instances ?? []}
        selectedInstance={selectedInstance}
        onSelectInstance={setSelectedInstance}
        activeTab={activeTab}
        onTabChange={setActiveTab}
        sseConnected={sseConnected}
      />

      <main className="max-w-7xl w-full mx-auto px-4 sm:px-6 py-6 flex-1 space-y-6">
        {activeTab === "control" && (
          <>
            <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
              <MetricCard
                icon={<Gauge className="w-4 h-4 text-teal-400" />}
                label="Framerate"
                value={currentOBS?.connected ? `${currentOBS.fps.toFixed(1)} fps` : "—"}
                sub={currentOBS?.connected ? `${currentOBS.frame_time_ms.toFixed(1)} ms render` : "OBS offline"}
              />
              <MetricCard
                icon={<Cpu className="w-4 h-4 text-amber-400" />}
                label="CPU / Memory"
                value={currentOBS?.connected ? `${currentOBS.cpu_usage.toFixed(1)}%` : "—"}
                sub={currentOBS?.connected ? `${currentOBS.memory_mb.toFixed(0)} MB RAM` : ""}
              />
              <MetricCard
                icon={<Radio className="w-4 h-4 text-[#ff4664]" />}
                label="Broadcast"
                value={currentOBS?.streaming ? "LIVE" : "Standby"}
                sub={currentOBS?.streaming_timecode || "Not streaming"}
              />
              <MetricCard
                icon={<Circle className="w-4 h-4 text-amber-400" />}
                label="Recording"
                value={currentOBS?.recording ? (currentOBS.recording_paused ? "Paused" : "Active") : "Idle"}
                sub={currentOBS?.recording_timecode || "Not recording"}
              />
            </div>

            <div className="flex flex-wrap gap-2">
              <button
                onClick={() =>
                  runAction(
                    { type: currentOBS?.recording ? "stop_recording" : "start_recording" },
                    currentOBS?.recording ? "Stopped recording" : "Started recording",
                  )
                }
                className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-semibold bg-[#131926] hover:bg-[#1a2234] border border-[#253047] cursor-pointer"
              >
                <Circle className="w-3.5 h-3.5 text-amber-400" />
                {currentOBS?.recording ? "Stop Recording" : "Start Recording"}
              </button>
              <button
                onClick={() =>
                  runAction({ type: "toggle_studio_mode", enabled: !studioMode }, "Toggled Studio Mode")
                }
                className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-semibold bg-[#131926] hover:bg-[#1a2234] border border-[#253047] cursor-pointer"
              >
                <Video className="w-3.5 h-3.5 text-teal-400" />
                Studio Mode: {studioMode ? "ON" : "OFF"}
              </button>
              <a
                href="/.well-known/mcp/server-card.json"
                target="_blank"
                rel="noreferrer"
                className="ml-auto inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-mono text-[#8b9bb4] hover:text-white bg-[#131926] border border-[#253047]"
              >
                MCP Server Card ↗
              </a>
            </div>

            <SceneGrid
              scenes={scenes}
              studioMode={studioMode}
              onSwitchScene={(name) => runAction({ type: "set_scene", scene_name: name }, `Switched to ${name}`)}
              onPreviewScene={(name) => runAction({ type: "set_preview_scene", scene_name: name }, `Staged ${name}`)}
              onTriggerTransition={() => runAction({ type: "trigger_transition" }, "Triggered transition")}
            />
          </>
        )}

        {activeTab === "audio" && (
          <AudioMixer
            inputs={audioInputs}
            onToggleMute={(name) => runAction({ type: "toggle_mute", input_name: name }, `Toggled mute: ${name}`)}
            onSetVolumeDb={(name, db) =>
              runAction({ type: "set_volume", input_name: name, volume_db: db }, `${name} → ${db.toFixed(1)} dB`)
            }
          />
        )}

        {activeTab === "automation" && (
          <AutomationPanel
            rules={rules}
            executions={executions}
            onToggleRule={(name, enabled) =>
              runAction({ type: "toggle_rule", rule_name: name, enabled }, `${name} → ${enabled ? "enabled" : "disabled"}`)
            }
            onTriggerRule={(name) => runAction({ type: "trigger_rule", rule_name: name }, `Triggered ${name}`)}
          />
        )}

        {activeTab === "visual" && <VisualMonitor sources={screenshots} />}

        {activeTab === "activity" && (
          <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
            <div className="rounded-xl border border-[#253047] bg-[#131926] p-4 space-y-3">
              <h2 className="text-sm font-semibold text-white flex items-center gap-2">
                <Activity className="w-4 h-4 text-[#ff4664]" /> Action Audit Log
              </h2>
              <div className="divide-y divide-[#253047] max-h-[500px] overflow-y-auto text-xs">
                {history.map((h) => (
                  <div key={h.id} className="py-2 flex items-center justify-between gap-2">
                    <div className="min-w-0">
                      <span className="font-mono text-white">{h.tool_name || h.action}</span>
                      <span className="text-[#8b9bb4] ml-2">{h.action}</span>
                    </div>
                    <div className="flex items-center gap-2 shrink-0 font-mono">
                      <span className={h.success ? "text-teal-400" : "text-rose-400"}>
                        {h.success ? "OK" : "ERR"}
                      </span>
                      <span className="text-[#8b9bb4]">{h.duration_ms}ms</span>
                    </div>
                  </div>
                ))}
              </div>
            </div>

            <div className="rounded-xl border border-[#253047] bg-[#131926] p-4 space-y-3">
              <h2 className="text-sm font-semibold text-white flex items-center gap-2">
                <BookOpen className="w-4 h-4 text-teal-400" /> Documentation
              </h2>
              <div className="flex flex-wrap gap-1.5">
                {docs.map((d) => (
                  <button
                    key={d.name}
                    onClick={async () => {
                      const res = await api.docHTML(d.name);
                      setActiveDoc({ title: res.title, html: res.html });
                    }}
                    className="px-2.5 py-1 rounded-md text-xs bg-[#1a2234] hover:bg-[#ff4664] text-white border border-[#253047] cursor-pointer"
                  >
                    {d.title}
                  </button>
                ))}
              </div>
              {activeDoc ? (
                <article
                  className="prose prose-invert prose-sm max-w-none max-h-[420px] overflow-y-auto border-t border-[#253047] pt-3"
                  dangerouslySetInnerHTML={{ __html: activeDoc.html }}
                />
              ) : (
                <p className="text-xs text-[#8b9bb4]">Select a document above to read embedded canonical docs.</p>
              )}
            </div>
          </div>
        )}
      </main>

      {toast && (
        <div className="fixed bottom-4 right-4 px-4 py-2 rounded-lg bg-[#1a2234] border border-[#ff4664]/50 text-xs font-medium text-white shadow-xl">
          {toast}
        </div>
      )}
    </div>
  );
};

const MetricCard: React.FC<{ icon: React.ReactNode; label: string; value: string; sub: string }> = ({
  icon,
  label,
  value,
  sub,
}) => (
  <div className="rounded-xl border border-[#253047] bg-[#131926] p-4">
    <div className="flex items-center justify-between text-xs text-[#8b9bb4] mb-1">
      <span>{label}</span>
      {icon}
    </div>
    <div className="text-xl font-bold tabular-nums text-white">{value}</div>
    <div className="text-[11px] text-[#8b9bb4] mt-0.5 truncate">{sub}</div>
  </div>
);
