"""Wire the trial into a disposable Vite source tree."""
import pathlib
import shutil
import sys

root = pathlib.Path(sys.argv[1]).resolve()
shadow = pathlib.Path(sys.argv[2]).resolve()
assert shadow != root and root not in shadow.parents
assert shadow.is_dir()
shutil.copyfile(root / "web/scripts/s4-frame-trial/adapter.tsx", shadow / "src/s4FrameTrial.tsx")
shutil.copyfile(root / "web/scripts/s4-frame-trial/selectTrialFrame.ts", shadow / "src/selectTrialFrame.ts")
path = shadow / "src/PreviewPlayer.tsx"
code = path.read_text()


def change(old, new):
    global code
    assert code.count(old) == 1, old
    code = code.replace(old, new)


change('import { useLowBandwidth } from "./useLowBandwidth";',
       'import { useLowBandwidth } from "./useLowBandwidth";\nimport { TrialVideoFrame } from "./s4FrameTrial";\nimport { selectTrialFrame } from "./selectTrialFrame";')
change('  const isFreeze = !!clip?.freeze_duration_sec;',
       '''  const isFreeze = !!clip?.freeze_duration_sec;
  const trial = use480 && !playing && !clip?.reverse && mediaFitMode !== "blur"
    ? selectTrialFrame(projectId, source, srcFrame) : null;''')
change('      {source && [parked, { key: activeVideoKey, url: proxyUrl }]',
       '''      {trial && <TrialVideoFrame key={trial.key + "/" + trial.frame}
        target={trial} defer={deferSeek} onReady={onPreviewReady}
        style={{
          position: "absolute", top: fg.top, left: fg.left, width: fg.width, height: fg.height,
          transformOrigin: "center center", transform: fg.transform,
          filter: colorFilter(effBrightness, effContrast, effSaturation, temperature, tint), zIndex: 1,
        }}
      />}
      {!trial && source && [parked, { key: activeVideoKey, url: proxyUrl }]''')
# Remounting the native video when beginning play must reinstall its seek listener.
change('proxyUrl, mediaFitMode, deferSeek, activeVideoKey]);',
       'proxyUrl, mediaFitMode, deferSeek, activeVideoKey, !!trial]);')
path.write_text(code)
