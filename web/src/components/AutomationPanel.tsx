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
      <div className="lg:col-span-2 rounded-xl border border-line bg-panel p-4 space-y-3">
        <div className="flex items-center justify-between">
          <h2 className="text-sm font-semibold text-chalk flex items-center gap-2">
            <Zap className="w-4 h-4 text-signal" /> Automation Rules ({rules.length})
          </h2>
        </div>

        {rules.length === 0 ? (
          <p className="text-xs text-muted py-6 text-center">
            No automation rules configured yet. Ask your AI assistant to create one with{" "}
            <code className="font-mono text-chalk">obs_automation</code>.
          </p>
        ) : (
          <div className="divide-y divide-line">
            {rules.map((r) => (
              <div key={r.id} className="py-3 flex items-center justify-between gap-3">
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="text-sm font-medium text-chalk truncate">{r.name}</span>
                    <span className="text-[10px] font-mono uppercase px-1.5 py-0.5 rounded bg-raised text-teal-300 border border-line">
                      {r.trigger_type}
                    </span>
                    <span className="text-[10px] font-mono text-muted">
                      runs: {r.run_count}
                    </span>
                  </div>
                  {r.description && (
                    <p className="text-xs text-muted truncate mt-0.5">{r.description}</p>
                  )}
                </div>
                <div className="flex items-center gap-2 shrink-0">
                  <button
                    onClick={() => onTriggerRule(r.name)}
                    className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-md text-xs font-medium bg-raised text-chalk hover:bg-tally hover:text-ink border border-line cursor-pointer"
                  >
                    <Play className="w-3 h-3" /> Run
                  </button>
                  <button
                    onClick={() => onToggleRule(r.name, !r.enabled)}
                    className={`inline-flex items-center gap-1 px-2.5 py-1.5 rounded-md text-xs font-medium border cursor-pointer ${
                      r.enabled
                        ? "bg-teal-500/15 text-teal-300 border-teal-500/30"
                        : "bg-raised text-muted border-line"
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

      <div className="rounded-xl border border-line bg-panel p-4 space-y-3">
        <h2 className="text-sm font-semibold text-chalk">Recent Executions</h2>
        {executions.length === 0 ? (
          <p className="text-xs text-muted py-4 text-center">No executions recorded yet.</p>
        ) : (
          <div className="space-y-2 max-h-96 overflow-y-auto">
            {executions.map((ex) => (
              <div
                key={ex.id}
                className="rounded-lg bg-raised border border-line p-2.5 text-xs space-y-1"
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="font-medium text-chalk truncate">{ex.rule_name}</span>
                  <span
                    className={`px-1.5 py-0.5 rounded text-[10px] font-mono uppercase ${
                      ex.status === "completed"
                        ? "bg-teal-500/15 text-teal-300"
                        : "bg-tally/15 text-signal"
                    }`}
                  >
                    {ex.status}
                  </span>
                </div>
                <div className="flex justify-between text-[11px] text-muted font-mono">
                  <span>{ex.trigger_type}</span>
                  <span>{ex.duration_ms}ms</span>
                </div>
                {ex.error && <p className="text-[11px] text-signal truncate">{ex.error}</p>}
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
};
