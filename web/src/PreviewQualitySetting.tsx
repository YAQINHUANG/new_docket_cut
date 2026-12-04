import { setPreviewQuality, usePreviewQuality, type PreviewQuality } from "./useLowBandwidth";

export function PreviewQualitySetting() {
  const quality = usePreviewQuality();
  return (
    <label className="preview-quality-setting">
      预览画质
      <select value={quality} onChange={(event) => setPreviewQuality(event.target.value as PreviewQuality)}>
        <option value="auto">自动</option>
        <option value="smooth">流畅优先（480p）</option>
        <option value="clear">清晰优先（720p）</option>
      </select>
    </label>
  );
}
