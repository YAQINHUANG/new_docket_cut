import { memo } from "react";

export const GroupToolbar = memo(function GroupToolbar({
  grouped, hasActiveGroup, hasClip, groupOptions, activeGroupId,
  onNew, onJoin, onLeave, onDelete, onDuplicate, onMoveLeft, onMoveRight, onDissolve, onSelectGroup,
}: {
  grouped: boolean;
  hasActiveGroup: boolean;
  hasClip: boolean;
  /** 项目中所有已存在的组（用于"加入本组"时选择目标组） */
  groupOptions: { id: number; label: string }[];
  /** 当前活动组 ID（"加入本组"的目标） */
  activeGroupId: number;
  onNew: () => void;
  onJoin: () => void;
  onLeave: () => void;
  onDelete: () => void;
  onDuplicate: () => void;
  onMoveLeft: () => void;
  onMoveRight: () => void;
  onDissolve: () => void;
  onSelectGroup: (id: number) => void;
}) {
  // 按钮缩减到 2/3 尺寸（用户要求），minHeight:30≈44×2/3，fontSize:12 避免过大
  const btn = { padding: "4px 6px", minHeight: 30, fontSize: 12 } as const;
  // 当前片段未分组时才显示目标组选择器（已分组时加入按钮 disabled，选择器无意义）
  const showGroupSelect = !grouped && groupOptions.length > 0;
  return (
    <div style={{ display: "flex", flexWrap: "wrap", gap: 6, marginBottom: 6, alignItems: "center" }}>
      <button style={btn} disabled={!hasClip || grouped} onClick={onNew} title="新建分组">新建分组</button>
      {showGroupSelect && (
        <select
          value={activeGroupId}
          onChange={(e) => onSelectGroup(Number(e.target.value))}
          disabled={!hasClip || grouped}
          aria-label="选择目标组"
          title="选择要加入的目标组"
          style={{ minHeight: 30, fontSize: 16, padding: "2px 4px", borderRadius: 4, border: "1px solid var(--color-border-2)", background: "var(--color-border)", color: "var(--color-text)" }}
        >
          {groupOptions.map((g) => <option key={g.id} value={g.id}>{g.label}</option>)}
        </select>
      )}
      <button style={btn} disabled={!hasClip || grouped || !hasActiveGroup} onClick={onJoin} title="加入当前选中的目标组">加入本组</button>
      <button style={btn} disabled={!grouped} onClick={onLeave} title="移出分组">移出分组</button>
      <button style={btn} disabled={!grouped} onClick={onMoveLeft} title="整组向左移动">◀ 整组左移</button>
      <button style={btn} disabled={!grouped} onClick={onMoveRight} title="整组向右移动">整组右移 ▶</button>
      <button style={btn} disabled={!grouped} onClick={onDuplicate} title="复制整组">复制整组</button>
      <button style={btn} disabled={!grouped} onClick={onDelete} title="删除整组">删除整组</button>
      <button style={btn} disabled={!grouped} onClick={onDissolve} title="解散分组">解散分组</button>
    </div>
  );
});
