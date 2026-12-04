import { memo, useRef } from "react";

export type TransformMode = 'off' | 'scale' | 'rotate';

export const ClipToolbar = memo(function ClipToolbar({
  hasClip,
  onSplit, onDelete, onMerge, onDuplicate, onFreeze, onReplace, onCut, onCopy, onPaste, canPaste,
  transformMode, onSetTransformMode, freezeClipId, freezeDuration,
}: {
  hasClip: boolean;
  onSplit?: () => void;
  onDelete?: () => void;
  onMerge?: () => void;
  onDuplicate?: () => void;
  onFreeze?: (seconds: number) => void;
  freezeClipId?: number;
  freezeDuration?: number;
  onReplace?: () => void;
  onCut?: () => void;
  onCopy?: () => void;
  onPaste?: () => void;
  canPaste?: boolean;
  transformMode?: TransformMode;
  onSetTransformMode?: (mode: TransformMode) => void;
}) {
  // v5.35 C-9: minHeight 使用 CSS 变量响应式（桌面端 30px / 移动端 44px via media query）
  const btn = { minHeight: "var(--toolbar-min-h)", fontSize: 12, padding: "4px 8px" } as const;
  // v5.35 C-8/D-8: 模式激活色镜像 --color-viz-mode-* 变量
  const activeBtnScale = {
    ...btn,
    background: transformMode === 'scale' ? "var(--color-viz-mode-scale)" : undefined,
    color: transformMode === 'scale' ? "white" : undefined,
  };
  const activeBtnRotate = {
    ...btn,
    background: transformMode === 'rotate' ? "var(--color-viz-mode-rotate)" : undefined,
    color: transformMode === 'rotate' ? "white" : undefined,
  };
  const durationInput = useRef<HTMLInputElement>(null);
  return (
    <div className="row" style={{ flexWrap: "wrap", gap: 4, margin: "8px 0" }}>
      <button style={btn} disabled={!hasClip} onClick={onSplit} title="分割当前片段" aria-label="分割当前片段">分割</button>
      <button style={btn} disabled={!hasClip} onClick={onDelete} title="删除当前片段" aria-label="删除当前片段">删除</button>
      <button style={btn} disabled={!hasClip} onClick={onMerge} title="与下一段合并" aria-label="与下一段合并">合并</button>
      <button style={btn} disabled={!hasClip} onClick={onCut} title="剪切当前片段到剪贴板" aria-label="剪切当前片段到剪贴板">剪切</button>
      <button style={btn} disabled={!hasClip} onClick={onCopy} title="复制当前片段到剪贴板" aria-label="复制当前片段到剪贴板">复制</button>
      <button style={btn} disabled={!canPaste} onClick={onPaste} title="粘贴剪贴板片段到当前位置" aria-label="粘贴剪贴板片段到当前位置">粘贴</button>
      <button style={btn} disabled={!hasClip} onClick={onDuplicate} title="快速复制当前片段（就地副本）" aria-label="快速复制当前片段">副本</button>
      {onFreeze && <label style={{ fontSize: 12 }}>定格秒数 <input
        key={`${freezeClipId}/${freezeDuration}`}
        ref={durationInput} type="number" min={0.04} max={30} step="any"
        defaultValue={freezeDuration ?? 0.5} required disabled={!hasClip}
        style={{ width: 60, minHeight: "var(--toolbar-min-h)" }}
      /></label>}
      <button style={btn} disabled={!hasClip} onClick={() => {
        const input = durationInput.current;
        if (input?.reportValidity()) onFreeze?.(input.valueAsNumber);
      }} aria-label="定格当前帧" title={freezeDuration ? "更新定格时长" : "按设置的时长定格当前帧"}>{freezeDuration ? "更新定格" : "❄ 定格"}</button>
      <button style={btn} disabled={!hasClip} onClick={onReplace} title="替换素材源：保留时间线位置和变换，只替换视频素材" aria-label="替换素材源">替换</button>
      <button
        style={activeBtnScale}
        disabled={!hasClip}
        aria-label="缩放模式"
        title="缩放模式：双指捏合缩放画面大小，单指拖动平移"
        onClick={() => onSetTransformMode?.(transformMode === 'scale' ? 'off' : 'scale')}
      >🔍 缩放</button>
      <button
        style={activeBtnRotate}
        disabled={!hasClip}
        aria-label="旋转模式"
        title="旋转模式：双指旋转画面角度，单指拖动平移"
        onClick={() => onSetTransformMode?.(transformMode === 'rotate' ? 'off' : 'rotate')}
      >🔄 旋转</button>
    </div>
  );
});
