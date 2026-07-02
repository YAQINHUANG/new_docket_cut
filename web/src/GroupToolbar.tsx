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
  // 移除 fontSize:12 让按钮继承 app.css 全局 button 规则的 font-size:16px（P2-F5：避免 iOS 聚焦放大）
  const btn = { padding: "4px 6px" } as const;
  return (
    <div style={{ display: "flex", flexWrap: "wrap", gap: 6, marginBottom: 6 }}>
      <button style={btn} disabled={!hasClip || grouped} onClick={onNew} title="新建分组">新建分组</button>
      <button style={btn} disabled={!hasClip || grouped || !hasActiveGroup} onClick={onJoin} title="加入当前活动组">加入本组</button>
      <button style={btn} disabled={!grouped} onClick={onLeave} title="移出分组">移出分组</button>
      <button style={btn} disabled={!grouped} onClick={onMoveLeft} title="整组向左移动">◀ 整组左移</button>
      <button style={btn} disabled={!grouped} onClick={onMoveRight} title="整组向右移动">整组右移 ▶</button>
      <button style={btn} disabled={!grouped} onClick={onDuplicate} title="复制整组">复制整组</button>
      <button style={btn} disabled={!grouped} onClick={onDelete} title="删除整组">删除整组</button>
      <button style={btn} disabled={!grouped} onClick={onDissolve} title="解散分组">解散分组</button>
    </div>
  );
});
