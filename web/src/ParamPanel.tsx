import type { Transform } from "./transform";

const ASPECTS = ["16:9", "9:16", "4:3", "3:4", "1:1", "21:9", "9:21"];

interface ParamPanelProps {
  transform: Transform;
  fitMode: string;
  onChange: (t: Transform) => void;
  onFitModeChange: (mode: string) => void;
  onSave: () => void;
  aspect: string;
  onAspectChange: (ratio: string) => void;
  onCopyAttrs: () => void;
  onReplaceSource: () => void;
  hasClip: boolean;
  volume?: number;
  muted?: boolean;
  onVolumeChange?: (v: number) => void;
  onMuteToggle?: () => void;
}

const btnStyle: React.CSSProperties = {
  padding: "4px 10px",
  fontSize: 12,
  cursor: "pointer",
  borderRadius: 4,
  border: "1px solid #555",
  background: "#333",
  color: "#eee",
};

const inputStyle: React.CSSProperties = {
  width: 72,
  padding: "3px 6px",
  fontSize: 12,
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

export function ParamPanel({
  transform,
  onChange,
  onFitModeChange,
  onSave,
  aspect,
  onAspectChange,
  onCopyAttrs,
  onReplaceSource,
  hasClip,
  volume = 1,
  muted = false,
  onVolumeChange,
  onMuteToggle,
}: ParamPanelProps) {
  const handleNumChange =
    (field: keyof Transform) => (e: React.ChangeEvent<HTMLInputElement>) => {
      const raw = e.target.value;
      // 允许空字符串、负号、小数点等中间态：仅在解析成功时更新
      if (raw === "" || raw === "-" || raw === "." || raw === "-.") {
        return; // 允许用户继续输入，不触发 onChange
      }
      const val = parseFloat(raw);
      if (!isNaN(val)) {
        onChange({ ...transform, [field]: val });
        onFitModeChange("custom");
      }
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
      {/* Row 1: Output ratio + Rotate + Flip */}
      <div style={{ display: "flex", gap: 8, alignItems: "center", flexWrap: "wrap" }}>
        <label style={labelStyle}>
          输出比例
          <select
            value={aspect}
            onChange={(e) => onAspectChange(e.target.value)}
            style={{ ...inputStyle, width: 80, marginLeft: 4 }}
            aria-label="输出比例"
          >
            {ASPECTS.map((a) => (
              <option key={a} value={a}>
                {a}
              </option>
            ))}
          </select>
        </label>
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
      <div style={{ display: "flex", gap: 12, flexWrap: "wrap" }}>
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
      </div>

      {/* Row 3.5: 音量控制 */}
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

      {/* Row 4: Actions */}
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
            onFitModeChange("custom");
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
        <button
          style={!hasClip ? { ...btnStyle, opacity: 0.4, cursor: "default" } : btnStyle}
          disabled={!hasClip}
          onClick={onReplaceSource}
        >
          替换素材
        </button>
      </div>
    </div>
  );
}
