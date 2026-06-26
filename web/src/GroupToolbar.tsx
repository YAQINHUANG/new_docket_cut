import { memo } from "react";

export const GroupToolbar = memo(function GroupToolbar({
  grouped, hasActiveGroup, hasClip,
  onNew, onJoin, onLeave, onDelete, onDuplicate, onMoveLeft, onMoveRight, onDissolve,
}: {
  grouped: boolean;
  hasActiveGroup: boolean;
  hasClip: boolean;
  onNew: () => void;
  onJoin: () => void;
  onLeave: () => void;
  onDelete: () => void;
  onDuplicate: () => void;
  onMoveLeft: () => void;
  onMoveRight: () => void;
  onDissolve: () => void;
}) {
  const btn = { fontSize: 12, padding: "4px 6px" } as const;
  return (
    <div style={{ display: "flex", flexWrap: "wrap", gap: 6, marginBottom: 6 }}>
      <button style={btn} disabled={!hasClip || grouped} onClick={onNew}>新建分组</button>
      <button style={btn} disabled={!hasClip || grouped || !hasActiveGroup} onClick={onJoin}>加入本组</button>
      <button style={btn} disabled={!grouped} onClick={onLeave}>移出分组</button>
      <button style={btn} disabled={!grouped} onClick={onMoveLeft}>◀ 整组左移</button>
      <button style={btn} disabled={!grouped} onClick={onMoveRight}>整组右移 ▶</button>
      <button style={btn} disabled={!grouped} onClick={onDuplicate}>复制整组</button>
      <button style={btn} disabled={!grouped} onClick={onDelete}>删除整组</button>
      <button style={btn} disabled={!grouped} onClick={onDissolve}>解散分组</button>
    </div>
  );
});
