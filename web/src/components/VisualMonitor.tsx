import React, { useState } from "react";
import { Camera, RefreshCw } from "lucide-react";
import type { ScreenshotSource } from "../types";

interface Props {
  sources: ScreenshotSource[];
}

export const VisualMonitor: React.FC<Props> = ({ sources }) => {
  const [nonce, setNonce] = useState(() => Date.now());

  if (sources.length === 0) {
    return (
      <div className="rounded-xl border border-[#253047] bg-[#131926] p-8 text-center text-sm text-[#8b9bb4]">
        No periodic screenshot sources configured. Create one with{" "}
        <code className="font-mono text-white">obs_screenshots(action=&quot;create_source&quot;)</code>.
      </div>
    );
  }

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between">
        <h2 className="text-sm font-semibold text-white flex items-center gap-2">
          <Camera className="w-4 h-4 text-[#ff4664]" /> Visual Monitor ({sources.length})
        </h2>
        <button
          onClick={() => setNonce(Date.now())}
          className="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-md text-xs font-medium bg-[#1a2234] hover:bg-[#253047] text-white border border-[#253047] cursor-pointer"
        >
          <RefreshCw className="w-3.5 h-3.5" /> Refresh Frames
        </button>
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
        {sources.map((src) => (
          <div
            key={src.id}
            className="rounded-xl border border-[#253047] bg-[#131926] overflow-hidden"
          >
            <div className="aspect-video bg-[#0b0f17] flex items-center justify-center">
              <img
                src={`${src.url}?t=${nonce}`}
                alt={src.name}
                className="w-full h-full object-cover"
              />
            </div>
            <div className="p-3 flex items-center justify-between text-xs">
              <div>
                <div className="font-semibold text-white">{src.name}</div>
                <div className="text-[#8b9bb4]">OBS: {src.source_name}</div>
              </div>
              <span className="font-mono text-[11px] px-2 py-0.5 rounded bg-[#1a2234] text-teal-300">
                {src.cadence_ms}ms
              </span>
            </div>
          </div>
        ))}
      </div>
    </div>
  );
};
