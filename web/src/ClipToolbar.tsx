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
  return (
    <div className="row" style={{ flexWrap: "wrap", gap: 4, margin: "8px 0" }}>
      <button disabled={!hasClip} onClick={onSplit} title="分割当前片段">分割</button>
      <button disabled={!hasClip} onClick={onDelete} title="删除当前片段">删除</button>
      <button disabled={!hasClip} onClick={onMerge} title="与下一段合并">合并</button>
      <button disabled={!hasClip} onClick={onDuplicate} title="复制当前片段">复制片段</button>
      <button disabled={!hasClip} onClick={onFreeze} title="定格当前帧">❄ Freeze</button>
      {/* O-23 上下文工具条替换按钮：复用 ParamPanel 的 onReplaceSource 逻辑（由 EditorPage 传递） */}
      <button disabled={!hasClip} onClick={onReplace} style={{ minHeight: 44 }} title="替换素材源">替换</button>
      <button disabled={!canUndo} onClick={onUndo} title="撤销上一步">撤销</button>
      <button disabled={!canRedo} onClick={onRedo} title="重做">重做</button>
    </div>
  );
});
