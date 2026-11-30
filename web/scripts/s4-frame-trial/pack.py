"""Generate independent Annex-B pictures and a private synthetic-only lookup."""
import hashlib
import json
import pathlib
import re
import struct
import subprocess as sp
import sys
import time
from fractions import Fraction

src = pathlib.Path(sys.argv[1])
destination = pathlib.Path(sys.argv[2])
quality = int(sys.argv[3])
key = hashlib.sha256(src.read_bytes() + f":avc:{quality}".encode()).hexdigest()[:24]
out = destination / key
out.mkdir(parents=True)
video = out / "packed.h264"
started = time.monotonic()


def probe(path, flag, entries):
    result = sp.check_output(
        ["ffprobe", "-v", "error", "-select_streams", "v:0", flag, "-show_entries", entries, "-of", "json", str(path)]
    )
    return json.loads(result)


stream = probe(src, "-show_streams", "stream=time_base,width,height")["streams"][0]
units = Fraction(stream["time_base"]) * 1000000
pts = [
    round(int(row["best_effort_timestamp"]) * units)
    for row in probe(src, "-show_frames", "frame=best_effort_timestamp")["frames"]
]
sp.run(["ffmpeg", "-nostdin", "-v", "error", "-threads", "2", "-i", str(src), "-an",
        "-map", "0:v:0", "-fps_mode", "passthrough", "-c:v", "libx264", "-threads", "2",
        "-profile:v", "baseline", "-level:v", "3.1", "-preset", "veryfast", "-crf", str(quality),
        "-g", "1", "-bf", "0", "-pix_fmt", "yuv420p", "-x264-params", "repeat-headers=1",
        "-f", "h264", str(video)], check=True)
encode_ms = round((time.monotonic() - started) * 1000)
packets = probe(video, "-show_packets", "packet=pos,size,flags")["packets"]
assert len(packets) == len(pts) and len(set(pts)) == len(pts)
lengths = []
with video.open("rb") as body:
    for idx, packet in enumerate(packets):
        assert "K" in packet["flags"]
        body.seek(int(packet["pos"]))
        data = body.read(int(packet["size"]))
        assert data and 0 <= idx < 1024
        entry = struct.pack(">dI", pts[idx], idx) + data
        (out / f"{idx}.bin").write_bytes(entry)
        lengths.append(len(entry))
quality_report = sp.run(
    ["ffmpeg", "-nostdin", "-v", "info", "-threads", "2", "-i", str(src), "-r", "25",
     "-threads", "2", "-i", str(video), "-lavfi", "[0:v][1:v]psnr", "-an", "-f", "null", "-"],
    check=True, encoding="utf-8", capture_output=True,
).stderr
psnr = re.findall(r"average:([0-9.]+|inf)", quality_report)
video.unlink()
print(json.dumps({"key": key, "pts": pts, "width": stream["width"], "height": stream["height"], "bytes": lengths,
                  "total": sum(lengths), "allocated": sum(part.stat().st_blocks * 512 for part in out.iterdir()),
                  "proxyToIndependentPSNR": psnr[-1] if psnr else None, "packThroughEncodeMs": encode_ms, "proxyBytes": src.stat().st_size, "prepareMs": round((time.monotonic() - started) * 1000),
                  "proxyHash": hashlib.sha256(src.read_bytes()).hexdigest()}))
