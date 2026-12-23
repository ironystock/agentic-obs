import React, { useState } from "react";
import ReactDOM from "react-dom/client";
import { useApp, useHostStyles } from "@modelcontextprotocol/ext-apps/react";
import { AudioMixer } from "./components/AudioMixer";
import { SceneGrid } from "./components/SceneGrid";
import type { AudioChannel, OBSStatus, SceneItem, ScreenshotSource } from "./types";
import "./styles.css";

interface ToolPayload {
  instances?: OBSStatus[];
  scenes?: string[];
  current_program?: string;
  current_preview?: string;
  studio_mode?: boolean;
  inputs?: AudioChannel[];
  sources?: ScreenshotSource[];
  instance?: string;
}

const MCPAppRoot: React.FC<{ slug: string }> = ({ slug }) => {
  const [payload, setPayload] = useState<ToolPayload>({});
  const [statusMsg, setStatusMsg] = useState<string>("Connected to host");

  const { app, isConnected, error } = useApp({
    appInfo: { name: `agentic-obs-${slug}`, version: "2.0.0" },
    capabilities: {},
    onAppCreated: (instance) => {
      instance.ontoolresult = (result) => {
        const sc = (result as { structuredContent?: ToolPayload }).structuredContent;
        if (sc && typeof sc === "object") {
          setPayload(sc);
          setStatusMsg("Live state synced");
        }
      };
    },
  });

  useHostStyles(app, app?.getHostContext());

  const callTool = async (name: string, args: Record<string, unknown>) => {
    if (!app) return;
    setStatusMsg(`Calling ${name}...`);
    const res = await app.callServerTool({ name, arguments: args });
    const sc = (res as { structuredContent?: ToolPayload }).structuredContent;
    if (sc) setPayload((prev) => ({ ...prev, ...sc }));
    setStatusMsg(`Updated via ${name}`);
  };

  if (error) {
    return (
      <div className="p-4 text-xs text-rose-300 bg-[#131926] rounded-lg border border-rose-500/40">
        MCP Apps connection error: {error.message}
      </div>
    );
  }

  return (
    <div className="p-3 space-y-3 bg-[#0b0f17] text-[#e6edf3] min-h-[160px]">
      <div className="flex items-center justify-between text-xs border-b border-[#253047] pb-2">
        <span className="font-semibold text-white">
          agentic<span className="text-[#ff4664]">-obs</span> · {slug}
        </span>
        <span className="font-mono text-[11px] text-[#8b9bb4]">
          {isConnected ? statusMsg : "Initializing MCP App..."}
        </span>
      </div>

      {slug === "status-dashboard" && (
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
          {(payload.instances ?? []).map((inst) => (
            <div
              key={inst.instance}
              className="rounded-lg bg-[#131926] border border-[#253047] p-3 text-xs space-y-1"
            >
              <div className="flex items-center justify-between">
                <span className="font-semibold text-white">{inst.instance}</span>
                <span className={inst.connected ? "text-teal-400" : "text-rose-400"}>
                  {inst.connected ? "Connected" : "Offline"}
                </span>
              </div>
              <div className="text-[#8b9bb4]">
                Scene: <span className="text-white">{inst.current_scene || "—"}</span>
              </div>
              <div className="flex gap-3 font-mono text-[11px] text-[#8b9bb4]">
                <span>{inst.fps?.toFixed(1) ?? "0"} fps</span>
                <span>{inst.streaming ? "ON AIR" : "Standby"}</span>
                <span>{inst.recording ? "REC" : "Idle"}</span>
              </div>
            </div>
          ))}
        </div>
      )}

      {slug === "scene-preview" && (
        <SceneGrid
          scenes={(payload.scenes ?? []).map(
            (name): SceneItem => ({
              name,
              is_program: name === payload.current_program,
              is_preview: name === payload.current_preview,
            }),
          )}
          studioMode={Boolean(payload.studio_mode)}
          onSwitchScene={(name) =>
            void callTool("obs_scenes", {
              action: "switch",
              instance: payload.instance,
              scene_name: name,
            })
          }
          onPreviewScene={(name) =>
            void callTool("obs_scenes", {
              action: "preview",
              instance: payload.instance,
              scene_name: name,
            })
          }
          onTriggerTransition={() =>
            void callTool("obs_output", {
              action: "trigger_transition",
              instance: payload.instance,
            })
          }
        />
      )}

      {slug === "audio-mixer" && (
        <AudioMixer
          inputs={payload.inputs ?? []}
          onToggleMute={(name) =>
            void callTool("obs_audio", {
              action: "toggle_mute",
              instance: payload.instance,
              input_name: name,
            })
          }
          onSetVolumeDb={(name, db) =>
            void callTool("obs_audio", {
              action: "set_volume",
              instance: payload.instance,
              input_name: name,
              volume_db: db,
            })
          }
        />
      )}

      {slug === "screenshot-gallery" && (
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5 text-xs">
          {(payload.sources ?? []).map((src) => (
            <div key={src.id} className="rounded-lg bg-[#131926] border border-[#253047] p-3">
              <div className="font-semibold text-white">{src.name}</div>
              <div className="text-[#8b9bb4]">
                {src.source_name} · {src.cadence_ms}ms
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
};

const rootEl = document.getElementById("root")!;
const slug = rootEl.getAttribute("data-mcp-app") ?? "status-dashboard";

ReactDOM.createRoot(rootEl).render(
  <React.StrictMode>
    <MCPAppRoot slug={slug} />
  </React.StrictMode>,
);
