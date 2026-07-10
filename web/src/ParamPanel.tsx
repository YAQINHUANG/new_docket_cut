import { memo, useState } from "react";
import type { Transform } from "./transform";
import type { Keyframe, AIPlanItem } from "./api";
import { hasKeyframeAt } from "./keyframeMath";

interface ParamPanelProps {
  transform: Transform;
  fitMode: string;
  onChange: (t: Transform) => void;
  onFitModeChange: (mode: string) => void;
  onSave: () => void;
  onCopyAttrs: () => void;
  onReplaceSource: () => void;
  hasClip: boolean;
  volume?: number;
  muted?: boolean;
  onVolumeChange?: (v: number) => void;
  onMuteToggle?: () => void;
  brightness?: number;
  contrast?: number;
  saturation?: number;
  temperature?: number;
  tint?: number;
  onColorChange?: (field: string, value: number) => void;
  fadeInSec?: number;
  fadeOutSec?: number;
  onFadeChange?: (field: "fade_in_sec" | "fade_out_sec", value: number) => void;
  reverse?: boolean;
  onReverseToggle?: () => void;
  currentSec?: number;
  keyframes?: Keyframe[];
  onAddKeyframe?: (property: string) => void;
  onDeleteKeyframe?: (kid: number) => void;
  planItems?: AIPlanItem[];
  currentClipIndex?: number;
  onApplyPlanItem?: (index: number) => void;
  onRejectPlanItem?: (index: number) => void;
  applyingPlan?: boolean;
  onPasteAttrs?: () => void;
  canPaste?: boolean;
}

const btnStyle: React.CSSProperties = {
  // ParamPanel 按钮保留 44pt 触摸命中区（Apple HIG），不参与本轮"功能区缩减到 2/3"。
  // 原因：属性面板含大量高频操作（粘贴/复制属性/调速/静音/倒放/关键帧/AI 建议），
  // 且与 input/range 滑块共存于高密度表单中，44pt 保证误触率最低。
  padding: "10px 16px",
  fontSize: 14,
  minHeight: 44,
  cursor: "pointer",
  borderRadius: 4,
  border: "1px solid #555",
  background: "#333",
  color: "#eee",
};

const inputStyle: React.CSSProperties = {
  width: 72,
  padding: "3px 6px",
  fontSize: 16,
  borderRadius: 4,
  border: "1px solid #555",
  background: "#222",
  color: "#eee",
};

const labelStyle: React.CSSProperties = {
  fontSize: 12,
  color: "#aaa",
  marginRight: 4,
};

// 关键帧开关按钮默认样式
const kfBtnStyle: React.CSSProperties = {
  // 触摸命中区 ≥ 44pt：padding 8px 10px + fontSize 13 + minHeight 44
  padding: "8px 10px",
  fontSize: 13,
  minHeight: 44,
  cursor: "pointer",
  borderRadius: 3,
  border: "1px solid #555",
  background: "#333",
  color: "#eee",
  lineHeight: 1,
};

// 关键帧开关按钮高亮样式（当前时间已有关键帧）
const kfBtnActiveStyle: React.CSSProperties = {
  ...kfBtnStyle,
  background: "#0a84ff",
  borderColor: "#0a84ff",
  color: "#fff",
};

export const ParamPanel = memo(function ParamPanel({
  transform,
  onChange,
  onFitModeChange,
  onSave,
  onCopyAttrs,
  onReplaceSource,
  hasClip,
  volume = 1,
  muted = false,
  onVolumeChange,
  onMuteToggle,
  brightness = 0,
  contrast = 1,
  saturation = 1,
  temperature = 0,
  tint = 0,
  onColorChange,
  fadeInSec = 0,
  fadeOutSec = 0,
  onFadeChange,
  reverse = false,
  onReverseToggle,
  currentSec = 0,
  keyframes,
  onAddKeyframe,
  onDeleteKeyframe,
  planItems,
  currentClipIndex,
  onApplyPlanItem,
  onRejectPlanItem,
  applyingPlan,
  onPasteAttrs,
  canPaste,
}: ParamPanelProps) {
  // Task 6: 高级折叠开关（默认折叠）。调色/音量/淡入淡出/倒放/AI建议 移入 details
  const [advancedOpen, setAdvancedOpen] = useState(false);

  const handleNumChange =
    (field: keyof Transform) => (e: React.ChangeEvent<HTMLInputElement>) => {
      const raw = e.target.value;
      // 允许空字符串、负号、小数点等中间态：仅在解析成功时更新
      if (raw === "" || raw === "-" || raw === "." || raw === "-.") {
        return; // 允许用户继续输入，不触发 onChange
      }
      const val = parseFloat(raw);
      if (!isNaN(val)) {
        // v3.8 FE-V38-010: scale 下限钳制到 0.1，与手势路径 applyScale 一致，防 0/负值导致画面消失
        const clamped = field === "scale" ? Math.max(0.1, val) : val;
        onChange({ ...transform, [field]: clamped });
        onFitModeChange("custom");
      }
    };

  // 调色滑块配置：字段/标签/范围/步长/默认值
  const colorConfigs: {
    field: "brightness" | "contrast" | "saturation" | "temperature" | "tint";
    label: string;
    min: number;
    max: number;
    step: number;
    def: number;
  }[] = [
    { field: "brightness", label: "亮度", min: -1, max: 1, step: 0.05, def: 0 },
    { field: "contrast", label: "对比度", min: 0, max: 2, step: 0.05, def: 1 },
    { field: "saturation", label: "饱和度", min: 0, max: 3, step: 0.05, def: 1 },
    { field: "temperature", label: "色温", min: -1, max: 1, step: 0.05, def: 0 },
    { field: "tint", label: "色调", min: -1, max: 1, step: 0.05, def: 0 },
  ];

  const colorValues: Record<string, number> = { brightness, contrast, saturation, temperature, tint };

  // 调色值显示格式：色温/色调用带符号整数，其余用百分比
  const fmtColor = (field: string, val: number) => {
    const pct = Math.round(val * 100);
    if (field === "temperature" || field === "tint") {
      return `${pct > 0 ? "+" : ""}${pct}`;
    }
    return `${pct}%`;
  };

  // ---- 关键帧开关 ----
  // 查找指定属性在当前时间是否已有关键帧，返回关键帧 id（未找到返回 undefined）
  const kfIdAt = (property: string): number | undefined => {
    if (!keyframes) return undefined;
    return keyframes.find(k => k.property === property && Math.abs(k.time_sec - currentSec) < 0.05)?.id;
  };
  const kfExists = (property: string): boolean => {
    if (!keyframes) return false;
    return hasKeyframeAt(keyframes, property, currentSec);
  };
  // 切换关键帧：已存在则删除，不存在则添加
  const handleKfToggle = (property: string) => {
    if (!hasClip) return;
    const kid = kfIdAt(property);
    if (kid !== undefined) {
      onDeleteKeyframe?.(kid);
    } else {
      onAddKeyframe?.(property);
    }
  };
  // 渲染关键帧开关按钮（◇），高亮表示当前时间已有关键帧
  const kfButton = (property: string) => {
    const exists = kfExists(property);
    const disabled = !hasClip || (!onAddKeyframe && !onDeleteKeyframe);
    return (
      <button
        aria-label={`Keyframe ${property}`}
        disabled={disabled}
        onClick={() => handleKfToggle(property)}
        style={exists ? kfBtnActiveStyle : kfBtnStyle}
      >
        ◇
      </button>
    );
  };

  return (
    <div
      style={{
        display: "flex",
        flexDirection: "column",
        gap: 8,
        padding: "8px 0",
      }}
    >
      {/* Row 1: Rotate + Flip（输出比例已移至 Timeline 全局控制行） */}
      <div style={{ display: "flex", gap: 8, alignItems: "center", flexWrap: "wrap" }}>
        <button
          style={btnStyle}
          onClick={() =>
            onChange({ ...transform, rotation: (transform.rotation + 90) % 360 })
          }
        >
          ↻90°
        </button>
        <button
          style={btnStyle}
          onClick={() =>
            onChange({ ...transform, flip_h: !transform.flip_h })
          }
        >
          水平镜像
        </button>
        <button
          style={btnStyle}
          onClick={() =>
            onChange({ ...transform, flip_v: !transform.flip_v })
          }
        >
          垂直翻转
        </button>
      </div>

      {/* Row 2: Transform inputs */}
      <div style={{ display: "flex", gap: 12, flexWrap: "wrap", alignItems: "center" }}>
        <label style={labelStyle}>
          X
          <input
            type="number"
            step="0.01"
            value={transform.tx}
            onChange={handleNumChange("tx")}
            onBlur={onSave}
            style={{ ...inputStyle, marginLeft: 4 }}
            aria-label="X"
          />
        </label>
        <label style={labelStyle}>
          Y
          <input
            type="number"
            step="0.01"
            value={transform.ty}
            onChange={handleNumChange("ty")}
            onBlur={onSave}
            style={{ ...inputStyle, marginLeft: 4 }}
            aria-label="Y"
          />
        </label>
        <label style={labelStyle}>
          缩放
          <input
            type="number"
            step="0.01"
            value={transform.scale}
            onChange={handleNumChange("scale")}
            onBlur={onSave}
            style={{ ...inputStyle, marginLeft: 4 }}
            aria-label="缩放"
          />
        </label>
        {/* D2 v3.4: scale/rotation 关键帧按钮移除 —— 导出滤镜链不实现这些属性的动画，
            保留会导致"预览动而导出静"的语义分叉。仅 brightness/contrast/saturation 有关键帧。 */}
        <label style={labelStyle}>
          旋转
          <input
            type="number"
            step="1"
            value={transform.rotation}
            onChange={handleNumChange("rotation")}
            onBlur={onSave}
            style={{ ...inputStyle, marginLeft: 4 }}
            aria-label="旋转"
          />
        </label>
      </div>

      {/* Row 3: Fit mode */}
      <div style={{ display: "flex", gap: 6 }}>
        <button
          style={!hasClip ? { ...btnStyle, opacity: 0.4, cursor: "default" } : btnStyle}
          disabled={!hasClip}
          onClick={() => onFitModeChange("contain")}
        >
          Contain
        </button>
        <button
          style={!hasClip ? { ...btnStyle, opacity: 0.4, cursor: "default" } : btnStyle}
          disabled={!hasClip}
          onClick={() => onFitModeChange("cover")}
        >
          Cover
        </button>
        <button
          style={{ ...btnStyle, opacity: 0.6, cursor: "default" }}
          disabled
        >
          Custom
        </button>
        <button
          style={!hasClip ? { ...btnStyle, opacity: 0.4, cursor: "default" } : btnStyle}
          disabled={!hasClip}
          onClick={() => onFitModeChange("blur")}
        >
          Blur
        </button>
      </div>

      {/* Row 4: Actions（常用属性操作，倒放已移入高级折叠）*/}
      <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
        <button
          style={!hasClip ? { ...btnStyle, opacity: 0.4, cursor: "default" } : btnStyle}
          disabled={!hasClip}
          onClick={() => {
            onChange({
              tx: 0,
              ty: 0,
              scale: 1,
              rotation: 0,
              flip_h: false,
              flip_v: false,
            });
            onFitModeChange("contain");
          }}
        >
          重置
        </button>
        <button
          style={!hasClip ? { ...btnStyle, opacity: 0.4, cursor: "default" } : btnStyle}
          disabled={!hasClip}
          onClick={onCopyAttrs}
        >
          复制属性
        </button>
        {onPasteAttrs && (
          <button
            style={!hasClip || !canPaste ? { ...btnStyle, opacity: 0.4, cursor: "default" } : btnStyle}
            disabled={!hasClip || !canPaste}
            onClick={onPasteAttrs}
            title={canPaste ? "粘贴已复制的属性" : "先复制属性"}
          >
            粘贴属性
          </button>
        )}
        <button
          style={!hasClip ? { ...btnStyle, opacity: 0.4, cursor: "default" } : btnStyle}
          disabled={!hasClip}
          onClick={onReplaceSource}
        >
          替换素材
        </button>
      </div>

      {/* Task 6: 高级折叠区块（调色/音量/淡入淡出/倒放/AI建议） */}
      <details
        open={advancedOpen}
        style={{ marginTop: 6 }}
      >
        <summary
          // 受控切换：jsdom 不会自动 toggle details，preventDefault 后由 React 状态驱动
          onClick={(e) => {
            e.preventDefault();
            setAdvancedOpen((o) => !o);
          }}
          style={{
            // 触摸命中区 ≥ 44pt
            fontSize: 12,
            color: "#aaa",
            padding: "10px 12px",
            background: "#2c2c2e",
            borderRadius: 6,
            cursor: "pointer",
            minHeight: 44,
            display: "flex",
            alignItems: "center",
            listStyle: "none",
          }}
        >
          {advancedOpen ? "▼" : "▶"} 高级（调色/音量/淡入淡出/倒放/AI建议）
        </summary>
        {/* 折叠时 display:none，使 jsdom 也能正确判定 toBeVisible */}
        <div
          style={{
            display: advancedOpen ? "flex" : "none",
            flexDirection: "column",
            gap: 8,
            padding: 6,
            marginTop: 4,
            background: "#0f0f12",
            borderRadius: 6,
          }}
        >
          {/* 调色（亮度/对比度/饱和度/色温/色调）+ ◇3 关键帧 */}
          <div style={{ display: "flex", flexDirection: "column", gap: 4 }}>
            {colorConfigs.map((cfg) => {
              const val = colorValues[cfg.field] ?? cfg.def;
              return (
                <div key={cfg.field} style={{ display: "flex", gap: 8, alignItems: "center" }}>
                  <label style={{ ...labelStyle, minWidth: 48 }}>{cfg.label}</label>
                  <input
                    type="range"
                    min={cfg.min}
                    max={cfg.max}
                    step={cfg.step}
                    value={val}
                    onChange={(e) => onColorChange?.(cfg.field, Number(e.target.value))}
                    onDoubleClick={() => onColorChange?.(cfg.field, cfg.def)}
                    disabled={!hasClip}
                    style={{ flex: 1, accentColor: "#0a84ff" }}
                    aria-label={cfg.label}
                  />
                  <span style={{ fontSize: 12, color: "#aaa", minWidth: 44, textAlign: "right" }}>
                    {fmtColor(cfg.field, val)}
                  </span>
                  {["brightness", "contrast", "saturation"].includes(cfg.field) && kfButton(cfg.field)}
                </div>
              );
            })}
          </div>

          {/* 音量控制 */}
          <div style={{ display: "flex", gap: 8, alignItems: "center" }}>
            <label style={labelStyle}>音量</label>
            <input
              type="range"
              min={0}
              max={200}
              step={5}
              value={muted ? 0 : Math.round(volume * 100)}
              onChange={(e) => onVolumeChange?.(Number(e.target.value) / 100)}
              disabled={!hasClip}
              style={{ flex: 1, accentColor: "#0a84ff" }}
              aria-label="音量"
            />
            <span style={{ fontSize: 12, color: "#aaa", minWidth: 44, textAlign: "right" }}>
              {muted ? "Muted" : `${Math.round(volume * 100)}%`}
            </span>
            <button
              style={!hasClip ? { ...btnStyle, opacity: 0.4, cursor: "default" } : muted ? { ...btnStyle, borderColor: "#0a84ff", color: "#0a84ff" } : btnStyle}
              disabled={!hasClip}
              onClick={() => onMuteToggle?.()}
              aria-label={muted ? "Unmute" : "Mute"}
            >
              {muted ? "🔇" : "🔊"}
            </button>
          </div>

          {/* 淡入淡出(L-10) */}
          <div style={{ display: "flex", gap: 12, alignItems: "center" }}>
            <label style={labelStyle}>
              淡入
              <input
                type="number"
                min={0}
                max={60}
                step={0.1}
                value={fadeInSec}
                onChange={(e) => {
                  const v = parseFloat(e.target.value);
                  // D3 v3.4: 钳制 [0, 60] 防负数（与后端 transformHandler 校验对齐，P1-4 v3.5 修正）
                  if (!isNaN(v)) onFadeChange?.("fade_in_sec", Math.min(60, Math.max(0, v)));
                }}
                disabled={!hasClip}
                style={{ ...inputStyle, marginLeft: 4 }}
                aria-label="淡入(秒)"
              />
              s
            </label>
            <label style={labelStyle}>
              淡出
              <input
                type="number"
                min={0}
                max={60}
                step={0.1}
                value={fadeOutSec}
                onChange={(e) => {
                  const v = parseFloat(e.target.value);
                  // D3 v3.4: 钳制 [0, 60] 防负数（P1-4 v3.5 修正，与后端对齐）
                  if (!isNaN(v)) onFadeChange?.("fade_out_sec", Math.min(60, Math.max(0, v)));
                }}
                disabled={!hasClip}
                style={{ ...inputStyle, marginLeft: 4 }}
                aria-label="淡出(秒)"
              />
              s
            </label>
          </div>

          {/* 倒放(L-15) */}
          <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
            <button
              style={!hasClip
                ? { ...btnStyle, opacity: 0.4, cursor: "default" }
                : reverse
                  ? { ...btnStyle, background: "#0a84ff", borderColor: "#0a84ff", color: "#fff" }
                  : btnStyle}
              disabled={!hasClip}
              onClick={() => onReverseToggle?.()}
              aria-label={reverse ? "Reverse (active)" : "Reverse"}
            >
              {reverse ? "◀◀ Reverse" : "Reverse"}
            </button>
          </div>

          {/* AI 建议区块：仅当 planItems 中有 clip_index === currentClipIndex 的条目时显示 (L-06) */}
          {planItems && currentClipIndex !== undefined && (() => {
            // 收集本片段相关条目，并保留原始 index 以便回传给父组件 handler
            const localItems = planItems
              .map((it, idx) => ({ it, idx }))
              .filter(({ it }) => it.clip_index === currentClipIndex);
            if (localItems.length === 0) return null;
            const actionLabel = (a: AIPlanItem["action"]) =>
              a === "split" ? "分割" : a === "delete" ? "删除" : a === "transform" ? "变换" : "调速";
            const actionColor = (a: AIPlanItem["action"]) =>
              a === "split" ? "#3b82f6"
              : a === "delete" ? "#ef4444"
              : a === "transform" ? "#a855f7"
              : "#22c55e";
            return (
              <div style={{ display: "flex", flexDirection: "column", gap: 4, padding: "6px 8px", border: "1px dashed #555", borderRadius: 4, background: "#1c1c1e" }}>
                <div style={{ fontSize: 12, color: "#ff9500", fontWeight: 600 }}>AI 建议</div>
                {localItems.map(({ it, idx }) => (
                  <div key={idx} style={{ display: "flex", gap: 8, alignItems: "center", fontSize: 12 }}>
                    <span style={{ color: actionColor(it.action), minWidth: 40 }}>{actionLabel(it.action)}</span>
                    <span style={{ color: "#aaa", flex: 1 }}>
                      {it.action === "split" && it.at_sec !== undefined && `at ${it.at_sec.toFixed(2)}s`}
                      {it.action === "transform" && it.fields && Object.entries(it.fields).map(([k, v]) => `${k}=${v}`).join(" ")}
                      {it.action === "speed" && it.speed !== undefined && `speed=${it.speed}x`}
                      {it.action === "delete" && "remove this clip"}
                    </span>
                    {onApplyPlanItem && (
                      <button style={{ ...btnStyle, opacity: applyingPlan ? 0.5 : 1 }} disabled={applyingPlan} onClick={() => onApplyPlanItem(idx)} aria-label={`Apply plan ${idx}`}>接受</button>
                    )}
                    {onRejectPlanItem && (
                      <button style={{ ...btnStyle, opacity: applyingPlan ? 0.5 : 1 }} disabled={applyingPlan} onClick={() => onRejectPlanItem(idx)} aria-label={`Reject plan ${idx}`}>拒绝</button>
                    )}
                  </div>
                ))}
              </div>
            );
          })()}
        </div>
      </details>
    </div>
  );
});
