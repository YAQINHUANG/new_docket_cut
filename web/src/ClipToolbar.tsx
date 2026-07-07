import { memo } from "react";

export const ClipToolbar = memo(function ClipToolbar({
  hasClip,
  onSplit, onDelete, onMerge, onDuplicate, onUndo, onRedo, canUndo, canRedo, onFreeze, onReplace
}: {
  hasClip: boolean;
  onSplit?: () => void;
  onDelete?: () => void;
  onMerge?: () => void;
  onDuplicate?: () => void;
  onUndo?: () => void;
  onRedo?: () => void;
  canUndo?: boolean;
  canRedo?: boolean;
  onFreeze?: () => void;
  onReplace?: () => void;
}) {
  // 按钮缩减到 2/3 尺寸（用户要求），minHeight:30≈44×2/3，fontSize:12
  const btn = { minHeight: 30, fontSize: 12, padding: "4px 8px" } as const;
  return (
    <div className="row" style={{ flexWrap: "wrap", gap: 4, margin: "8px 0" }}>
      <button style={btn} disabled={!hasClip} onClick={onSplit} title="分割当前片段">分割</button>
      <button style={btn} disabled={!hasClip} onClick={onDelete} title="删除当前片段">删除</button>
      <button style={btn} disabled={!hasClip} onClick={onMerge} title="与下一段合并">合并</button>
      <button style={btn} disabled={!hasClip} onClick={onDuplicate} title="复制当前片段">复制片段</button>
      <button style={btn} disabled={!hasClip} onClick={onFreeze} title="定格当前帧">❄ 定格</button>
      {/* O-23 上下文工具条替换按钮：复用 ParamPanel 的 onReplaceSource 逻辑（由 EditorPage 传递） */}
      <button style={btn} disabled={!hasClip} onClick={onReplace} title="替换素材源">替换</button>
      <button style={btn} disabled={!canUndo} onClick={onUndo} title="撤销上一步">撤销</button>
      <button style={btn} disabled={!canRedo} onClick={onRedo} title="重做">重做</button>
    </div>
  );
});
