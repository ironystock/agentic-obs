import React from "react";
import { Play, Power, Zap } from "lucide-react";
import type { AutomationRule, RuleExecution } from "../types";

interface Props {
  rules: AutomationRule[];
  executions: RuleExecution[];
  onToggleRule: (name: string, enabled: boolean) => void;
  onTriggerRule: (name: string) => void;
}

export const AutomationPanel: React.FC<Props> = ({
  rules,
  executions,
  onToggleRule,
  onTriggerRule,
}) => {
  return (
    <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
      <div className="lg:col-span-2 rounded-xl border border-[#253047] bg-[#131926] p-4 space-y-3">
        <div className="flex items-center justify-between">
          <h2 className="text-sm font-semibold text-white flex items-center gap-2">
            <Zap className="w-4 h-4 text-[#ff4664]" /> Automation Rules ({rules.length})
          </h2>
        </div>

        {rules.length === 0 ? (
          <p className="text-xs text-[#8b9bb4] py-6 text-center">
            No automation rules configured yet. Ask your AI assistant to create one with{" "}
            <code className="font-mono text-white">obs_automation</code>.
          </p>
        ) : (
          <div className="divide-y divide-[#253047]">
            {rules.map((r) => (
              <div key={r.id} className="py-3 flex items-center justify-between gap-3">
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="text-sm font-medium text-white truncate">{r.name}</span>
                    <span className="text-[10px] font-mono uppercase px-1.5 py-0.5 rounded bg-[#1a2234] text-teal-300 border border-[#253047]">
                      {r.trigger_type}
                    </span>
                    <span className="text-[10px] font-mono text-[#8b9bb4]">
                      runs: {r.run_count}
                    </span>
                  </div>
                  {r.description && (
                    <p className="text-xs text-[#8b9bb4] truncate mt-0.5">{r.description}</p>
                  )}
                </div>
                <div className="flex items-center gap-2 shrink-0">
                  <button
                    onClick={() => onTriggerRule(r.name)}
                    className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-md text-xs font-medium bg-[#1a2234] hover:bg-[#ff4664] text-white border border-[#253047] cursor-pointer"
                  >
                    <Play className="w-3 h-3" /> Run
                  </button>
                  <button
                    onClick={() => onToggleRule(r.name, !r.enabled)}
                    className={`inline-flex items-center gap-1 px-2.5 py-1.5 rounded-md text-xs font-medium border cursor-pointer ${
                      r.enabled
                        ? "bg-teal-500/15 text-teal-300 border-teal-500/30"
                        : "bg-slate-800 text-slate-400 border-slate-700"
                    }`}
                  >
                    <Power className="w-3 h-3" /> {r.enabled ? "On" : "Off"}
                  </button>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      <div className="rounded-xl border border-[#253047] bg-[#131926] p-4 space-y-3">
        <h2 className="text-sm font-semibold text-white">Recent Executions</h2>
        {executions.length === 0 ? (
          <p className="text-xs text-[#8b9bb4] py-4 text-center">No executions recorded yet.</p>
        ) : (
          <div className="space-y-2 max-h-96 overflow-y-auto">
            {executions.map((ex) => (
              <div
                key={ex.id}
                className="rounded-lg bg-[#1a2234] border border-[#253047] p-2.5 text-xs space-y-1"
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="font-medium text-white truncate">{ex.rule_name}</span>
                  <span
                    className={`px-1.5 py-0.5 rounded text-[10px] font-mono uppercase ${
                      ex.status === "completed"
                        ? "bg-teal-500/15 text-teal-300"
                        : "bg-rose-500/15 text-rose-300"
                    }`}
                  >
                    {ex.status}
                  </span>
                </div>
                <div className="flex justify-between text-[11px] text-[#8b9bb4] font-mono">
                  <span>{ex.trigger_type}</span>
                  <span>{ex.duration_ms}ms</span>
                </div>
                {ex.error && <p className="text-[11px] text-rose-300 truncate">{ex.error}</p>}
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
};
