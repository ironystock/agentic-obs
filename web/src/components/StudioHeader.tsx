import React from "react";
import { Radio, Circle, Monitor, Volume2, Zap, Camera, History, Wifi, WifiOff } from "lucide-react";
import type { OBSStatus } from "../types";

export type TabKey = "control" | "audio" | "automation" | "visual" | "activity";

interface Props {
  version: string;
  instances: OBSStatus[];
  selectedInstance: string;
  onSelectInstance: (name: string) => void;
  activeTab: TabKey;
  onTabChange: (tab: TabKey) => void;
  sseConnected: boolean;
}

export const StudioHeader: React.FC<Props> = ({
  version,
  instances,
  selectedInstance,
  onSelectInstance,
  activeTab,
  onTabChange,
  sseConnected,
}) => {
  const current = instances.find((i) => i.instance === selectedInstance) ?? instances[0];

  const tabs: { key: TabKey; label: string; icon: React.ReactNode }[] = [
    { key: "control", label: "Control Room", icon: <Monitor className="w-4 h-4" /> },
    { key: "audio", label: "Audio Mixer", icon: <Volume2 className="w-4 h-4" /> },
    { key: "automation", label: "Automation", icon: <Zap className="w-4 h-4" /> },
    { key: "visual", label: "Visual Monitor", icon: <Camera className="w-4 h-4" /> },
    { key: "activity", label: "Activity & Docs", icon: <History className="w-4 h-4" /> },
  ];

  return (
    <header className="border-b border-[#253047] bg-[#101623]/95 backdrop-blur sticky top-0 z-20">
      <div className="max-w-7xl mx-auto px-4 sm:px-6 py-3 flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <div className="w-8 h-8 rounded-lg bg-[#ff4664]/15 border border-[#ff4664]/40 flex items-center justify-center text-[#ff4664] font-bold">
            A
          </div>
          <div>
            <div className="flex items-center gap-2">
              <span className="font-semibold tracking-tight text-white">
                agentic<span className="text-[#ff4664]">-obs</span>
              </span>
              <span className="text-[11px] font-mono px-1.5 py-0.5 rounded bg-[#1a2234] text-[#8b9bb4] border border-[#253047]">
                v{version}
              </span>
            </div>
            <p className="text-[11px] text-[#8b9bb4]">Broadcast Control Room · MCP 2026-07-28</p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {instances.length > 1 && (
            <select
              value={selectedInstance}
              onChange={(e) => onSelectInstance(e.target.value)}
              className="bg-[#1a2234] border border-[#253047] text-xs rounded-md px-2.5 py-1.5 text-white focus:outline-none focus:border-[#ff4664]"
            >
              {instances.map((i) => (
                <option key={i.instance} value={i.instance}>
                  OBS: {i.instance} ({i.connected ? "online" : "offline"})
                </option>
              ))}
            </select>
          )}

          {current?.streaming && (
            <span className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-semibold bg-[#ff4664]/20 text-[#ff4664] border border-[#ff4664]/40 animate-pulse">
              <Radio className="w-3.5 h-3.5" /> ON AIR
            </span>
          )}
          {current?.recording && (
            <span className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-semibold bg-amber-500/15 text-amber-400 border border-amber-500/30">
              <Circle className="w-3 h-3 fill-current" /> REC {current.recording_paused ? "(PAUSED)" : ""}
            </span>
          )}
          <span
            className={`inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-medium border ${
              current?.connected
                ? "bg-teal-500/10 text-teal-300 border-teal-500/30"
                : "bg-rose-500/10 text-rose-300 border-rose-500/30"
            }`}
          >
            {current?.connected ? <Wifi className="w-3.5 h-3.5" /> : <WifiOff className="w-3.5 h-3.5" />}
            {current?.connected ? `OBS ${current.obs_version || "Connected"}` : "OBS Disconnected"}
          </span>
          <span
            title="Live Server-Sent Events stream"
            className={`text-[11px] font-mono px-2 py-1 rounded border ${
              sseConnected
                ? "bg-emerald-500/10 text-emerald-300 border-emerald-500/30"
                : "bg-slate-800 text-slate-400 border-slate-700"
            }`}
          >
            {sseConnected ? "SSE LIVE" : "SSE RETRY"}
          </span>
        </div>
      </div>

      <nav className="max-w-7xl mx-auto px-4 sm:px-6 flex gap-1 overflow-x-auto">
        {tabs.map((t) => {
          const active = activeTab === t.key;
          return (
            <button
              key={t.key}
              onClick={() => onTabChange(t.key)}
              className={`inline-flex items-center gap-2 px-3.5 py-2 text-xs font-medium border-b-2 transition-colors whitespace-nowrap cursor-pointer ${
                active
                  ? "border-[#ff4664] text-white"
                  : "border-transparent text-[#8b9bb4] hover:text-white"
              }`}
            >
              {t.icon}
              {t.label}
            </button>
          );
        })}
      </nav>
    </header>
  );
};
