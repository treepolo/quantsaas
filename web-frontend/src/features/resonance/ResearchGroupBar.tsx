import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FolderPlus, Trash2 } from "lucide-react";
import { MarketSourcePicker } from "./MarketSourcePicker";
import { marketSourceKey } from "../../shared/lib/marketChartSources";
import { type MarketChartSource } from "../../shared/services/marketData";
import { resonanceApi, type ResearchGroup } from "../../shared/services/resonance";
import { cn } from "../../shared/lib/cn";

type ResearchGroupBarProps = {
  activeGroupId: number;
  onSelectGroup: (groupId: number) => void;
  sources: MarketChartSource[];
  onGroupChanged?: () => void;
};

export function ResearchGroupBar({
  activeGroupId,
  onSelectGroup,
  sources,
  onGroupChanged
}: ResearchGroupBarProps) {
  const queryClient = useQueryClient();
  const groupsQuery = useQuery({
    queryKey: ["research-groups"],
    queryFn: resonanceApi.listResearchGroups
  });

  const groups: ResearchGroup[] = groupsQuery.data?.items ?? [];
  const activeGroup = useMemo(
    () => groups.find((g) => g.id === activeGroupId) ?? groups.find((g) => g.is_default) ?? groups[0],
    [groups, activeGroupId]
  );

  const [creating, setCreating] = useState(false);
  const [newName, setNewName] = useState("");

  const availableSources = useMemo(() => {
    const existingIds = new Set((activeGroup?.items ?? []).map((it) => it.instrument_id));
    return sources.filter((s) => s.can_backtest && s.interval === "1d" && !existingIds.has(s.instrument.id));
  }, [sources, activeGroup]);

  const invalidate = () => {
    queryClient.invalidateQueries({ queryKey: ["research-groups"] });
    queryClient.invalidateQueries({ queryKey: ["factor-research-coverage"] });
    queryClient.invalidateQueries({ queryKey: ["factor-dynamic-coverage"] });
    queryClient.invalidateQueries({ queryKey: ["engine-research-coverage"] });
    queryClient.invalidateQueries({ queryKey: ["behavior-research-coverage"] });
    onGroupChanged?.();
  };

  const createMut = useMutation({
    mutationFn: (name: string) => resonanceApi.createResearchGroup({ name, instrument_ids: [] }),
    onSuccess: (created) => {
      setCreating(false);
      setNewName("");
      onSelectGroup(created.id);
      invalidate();
    }
  });

  const updateMut = useMutation({
    mutationFn: (payload: { id: number; instrument_ids: string[] }) =>
      resonanceApi.updateResearchGroup(payload.id, { instrument_ids: payload.instrument_ids }),
    onSuccess: () => {
      invalidate();
    }
  });

  const deleteMut = useMutation({
    mutationFn: (id: number) => resonanceApi.deleteResearchGroup(id),
    onSuccess: () => {
      const fallback = groups.find((g) => g.is_default) ?? groups[0];
      if (fallback) onSelectGroup(fallback.id);
      invalidate();
    }
  });

  const handleAddInstrument = (instId: string) => {
    if (!activeGroup || !instId) return;
    const nextIds = [...activeGroup.items.map((it) => it.instrument_id), instId];
    updateMut.mutate({ id: activeGroup.id, instrument_ids: nextIds });
  };

  return (
    <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-white/10 bg-slate-950/50 px-3 py-2">
      <div className="flex flex-wrap items-center gap-1.5">
        <span className="mr-1 text-xs font-semibold text-slate-400">選定清單：</span>
        {groups.map((g) => {
          const isSelected = activeGroup?.id === g.id;
          return (
            <button
              key={g.id}
              type="button"
              onClick={() => onSelectGroup(g.id)}
              className={cn(
                "inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 text-xs font-medium transition",
                isSelected
                  ? "border-teal-400/50 bg-teal-400/15 text-teal-200"
                  : "border-white/10 bg-white/[0.02] text-slate-400 hover:text-slate-200"
              )}
            >
              <span>{g.name}</span>
              <span className="font-mono text-[10px] opacity-75">{g.items.length}</span>
            </button>
          );
        })}

        {creating ? (
          <form
            className="inline-flex items-center gap-1"
            onSubmit={(e) => {
              e.preventDefault();
              if (newName.trim()) createMut.mutate(newName.trim());
            }}
          >
            <input
              autoFocus
              value={newName}
              onChange={(e) => setNewName(e.target.value)}
              placeholder="分組名稱（如 半導體指數）"
              className="h-7 w-44 rounded-md border border-teal-400/40 bg-slate-900 px-2 text-xs text-slate-100 outline-none"
            />
            <button
              type="submit"
              disabled={!newName.trim() || createMut.isPending}
              className="h-7 rounded-md bg-teal-500/20 px-2 text-xs font-semibold text-teal-200 hover:bg-teal-500/30"
            >
              建立
            </button>
            <button
              type="button"
              onClick={() => {
                setCreating(false);
                setNewName("");
              }}
              className="h-7 rounded-md px-1.5 text-xs text-slate-400 hover:text-slate-200"
            >
              取消
            </button>
          </form>
        ) : (
          <button
            type="button"
            onClick={() => setCreating(true)}
            className="inline-flex items-center gap-1 rounded-lg border border-dashed border-white/15 px-2.5 py-1 text-xs text-slate-400 hover:border-teal-400/40 hover:text-teal-200"
          >
            <FolderPlus className="h-3.5 w-3.5" />
            新增分組
          </button>
        )}
      </div>

      {activeGroup && (
        <div className="flex flex-wrap items-center gap-1.5">
          <MarketSourcePicker
            sources={availableSources}
            value=""
            placeholder="＋ 加入行情到此分組..."
            hideInterval
            onChange={(key) => {
              const found = availableSources.find((s) => marketSourceKey(s) === key);
              if (found) handleAddInstrument(found.instrument.id);
            }}
          />
          {!activeGroup.is_default && (
            <button
              type="button"
              disabled={deleteMut.isPending}
              onClick={() => {
                if (window.confirm(`確定刪除「${activeGroup.name}」分組？`)) {
                  deleteMut.mutate(activeGroup.id);
                }
              }}
              className="inline-flex h-9 items-center gap-1 rounded-lg border border-rose-500/30 bg-rose-500/10 px-2.5 text-xs text-rose-300 hover:bg-rose-500/20"
              title="刪除此分組"
            >
              <Trash2 className="h-3.5 w-3.5" />
            </button>
          )}
        </div>
      )}
    </div>
  );
}
