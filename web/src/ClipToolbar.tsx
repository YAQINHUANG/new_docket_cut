import { memo } from "react";

export const ClipToolbar = memo(function ClipToolbar({
  hasClip,
  onSplit, onDelete, onMerge, onDuplicate, onUndo, onRedo, canUndo, canRedo, onFreeze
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
}) {
  return (
    <div className="row" style={{ flexWrap: "wrap", gap: 4, margin: "8px 0" }}>
      <button disabled={!hasClip} onClick={onSplit}>分割</button>
      <button disabled={!hasClip} onClick={onDelete}>删除</button>
      <button disabled={!hasClip} onClick={onMerge}>合并</button>
      <button disabled={!hasClip} onClick={onDuplicate}>复制片段</button>
      <button disabled={!hasClip} onClick={onFreeze}>❄ Freeze</button>
      <button disabled={!canUndo} onClick={onUndo}>撤销</button>
      <button disabled={!canRedo} onClick={onRedo}>重做</button>
    </div>
  );
});
