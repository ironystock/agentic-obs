import React, { useState } from "react";
import { Volume2, VolumeX } from "lucide-react";
import { dbToSlider, sliderToDb } from "../api";
import type { AudioChannel } from "../types";

interface Props {
  inputs: AudioChannel[];
  onToggleMute: (name: string) => void;
  onSetVolumeDb: (name: string, db: number) => void;
}

export const AudioMixer: React.FC<Props> = ({ inputs, onToggleMute, onSetVolumeDb }) => {
  const [dragging, setDragging] = useState<Record<string, number>>({});

  if (inputs.length === 0) {
    return (
      <div className="rounded-xl border border-[#253047] bg-[#131926] p-8 text-center text-sm text-[#8b9bb4]">
        No OBS audio inputs detected.
      </div>
    );
  }

  return (
    <div className="space-y-3">
      {inputs.map((ch) => {
        const sliderVal = dragging[ch.name] ?? dbToSlider(ch.volume_db);
        const liveDb = dragging[ch.name] !== undefined ? sliderToDb(dragging[ch.name]) : ch.volume_db;
        const dbLabel = !Number.isFinite(liveDb) || liveDb <= -99 ? "-∞ dB" : `${liveDb.toFixed(1)} dB`;

        return (
          <div
            key={ch.name}
            className={`rounded-xl border border-[#253047] bg-[#131926] p-4 transition ${
              ch.muted ? "opacity-65" : ""
            }`}
          >
            <div className="flex items-center justify-between gap-3 mb-3">
              <div className="min-w-0">
                <div className="flex items-center gap-2">
                  <span className="text-sm font-semibold text-white truncate">{ch.name}</span>
                  <span className="text-[10px] font-mono uppercase px-1.5 py-0.5 rounded bg-[#1a2234] text-[#8b9bb4]">
                    {ch.input_kind}
                  </span>
                </div>
              </div>
              <div className="flex items-center gap-2.5 shrink-0">
                <span className="text-xs font-mono tabular-nums text-[#8b9bb4] w-16 text-right">
                  {dbLabel}
                </span>
                <button
                  onClick={() => onToggleMute(ch.name)}
                  aria-label={ch.muted ? `Unmute ${ch.name}` : `Mute ${ch.name}`}
                  className={`w-9 h-9 rounded-lg flex items-center justify-center border transition cursor-pointer ${
                    ch.muted
                      ? "bg-[#ff4664] border-[#ff4664] text-white"
                      : "bg-[#1a2234] border-[#253047] text-slate-200 hover:border-[#ff4664]"
                  }`}
                >
                  {ch.muted ? <VolumeX className="w-4 h-4" /> : <Volume2 className="w-4 h-4" />}
                </button>
              </div>
            </div>

            <input
              type="range"
              min={0}
              max={100}
              step={1}
              value={sliderVal}
              onChange={(e) => {
                const v = Number(e.target.value);
                setDragging((prev) => ({ ...prev, [ch.name]: v }));
              }}
              onMouseUp={(e) => {
                const v = Number((e.target as HTMLInputElement).value);
                setDragging((prev) => {
                  const cp = { ...prev };
                  delete cp[ch.name];
                  return cp;
                });
                onSetVolumeDb(ch.name, sliderToDb(v));
              }}
              onTouchEnd={(e) => {
                const v = Number((e.target as HTMLInputElement).value);
                setDragging((prev) => {
                  const cp = { ...prev };
                  delete cp[ch.name];
                  return cp;
                });
                onSetVolumeDb(ch.name, sliderToDb(v));
              }}
              className="w-full studio-fader"
            />

            <div className="flex justify-between text-[10px] font-mono text-[#8b9bb4] mt-1.5">
              <span>-∞</span>
              <span>-18</span>
              <span>-9</span>
              <span>-3</span>
              <span>0 dB</span>
            </div>
          </div>
        );
      })}
    </div>
  );
};
