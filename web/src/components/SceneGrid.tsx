import React from "react";
import { ArrowRightLeft, Layers } from "lucide-react";
import type { SceneItem } from "../types";

interface Props {
  scenes: SceneItem[];
  studioMode: boolean;
  onSwitchScene: (name: string) => void;
  onPreviewScene?: (name: string) => void;
  onTriggerTransition?: () => void;
}

export const SceneGrid: React.FC<Props> = ({
  scenes,
  studioMode,
  onSwitchScene,
  onPreviewScene,
  onTriggerTransition,
}) => {
  if (scenes.length === 0) {
    return (
      <div className="rounded-xl border border-line bg-panel p-8 text-center text-sm text-muted">
        No OBS scenes available. Connect OBS Studio to populate scenes.
      </div>
    );
  }

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap gap-2 items-center justify-between">
        <h2 className="text-sm font-semibold text-chalk flex items-center gap-2">
          <Layers className="w-4 h-4 text-signal" /> Scenes ({scenes.length})
        </h2>
        {studioMode && onTriggerTransition && (
          <button
            onClick={onTriggerTransition}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-md text-xs font-semibold bg-tally hover:bg-signal text-ink transition cursor-pointer"
          >
            <ArrowRightLeft className="w-3.5 h-3.5" /> Transition Preview → Program
          </button>
        )}
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
        {scenes.map((sc) => {
          const ringClass = sc.is_program
            ? "border-tally ring-1 ring-tally/50"
            : sc.is_preview
              ? "border-teal-400 ring-1 ring-teal-400/40"
              : "border-line hover:border-muted";
          return (
            <div
              key={sc.name}
              className={`rounded-xl bg-panel border overflow-hidden transition ${ringClass}`}
            >
              {sc.thumbnail_url ? (
                <div className="aspect-video bg-ink relative overflow-hidden">
                  <img
                    src={sc.thumbnail_url}
                    alt={sc.name}
                    className="w-full h-full object-cover"
                    loading="lazy"
                  />
                  {sc.is_program && (
                    <span className="absolute top-2 left-2 px-2 py-0.5 rounded text-[10px] font-bold tracking-wider bg-tally text-ink">
                      PROGRAM
                    </span>
                  )}
                  {sc.is_preview && !sc.is_program && (
                    <span className="absolute top-2 left-2 px-2 py-0.5 rounded text-[10px] font-bold tracking-wider bg-teal-500 text-ink">
                      PREVIEW
                    </span>
                  )}
                </div>
              ) : null}

              <div className="p-3 flex items-center justify-between gap-2">
                <div className="min-w-0">
                  <div className="text-sm font-medium text-chalk truncate">{sc.name}</div>
                  {sc.is_preview && !sc.thumbnail_url && (
                    <div className="font-mono text-[10px] tracking-wider text-teal-300">PREVIEW</div>
                  )}
                </div>
                <div className="flex items-center gap-1.5 shrink-0">
                  {studioMode && onPreviewScene && (
                    <button
                      onClick={() => onPreviewScene(sc.name)}
                      className="px-2 py-1 rounded text-[11px] font-medium bg-raised hover:bg-teal-500/20 text-teal-300 border border-line cursor-pointer"
                    >
                      Stage
                    </button>
                  )}
                  <button
                    onClick={() => onSwitchScene(sc.name)}
                    disabled={sc.is_program}
                    className={`px-2.5 py-1 rounded text-[11px] font-semibold transition cursor-pointer ${
                      sc.is_program
                        ? "bg-tally/20 text-signal cursor-default"
                        : "bg-raised text-chalk hover:bg-tally hover:text-ink border border-line"
                    }`}
                  >
                    {sc.is_program ? "Program" : "Cut"}
                  </button>
                </div>
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
};
