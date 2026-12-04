"""Seed a loopback editor with two simple, two textured, and one legacy video."""
import pathlib
import subprocess
import sys

directory = pathlib.Path(sys.argv[1])
directory.mkdir()
for ident in range(1, 6):
    base = f"testsrc2=s=854x480:r=25:d=8,noise=alls=66:allf=t+u:all_seed={100+ident}" if ident in (3, 4) else (
        f"color=c={['navy','purple','black','black','orange'][ident-1]}:s=854x480:r=25:d=8"
    )
    tiles = [base, "drawbox=x=22:y=210:w=804:h=56:color=black:t=fill"]
    for bit in range(11):
        check = f":enable='bitand(n,{2**bit})'" if bit < 8 else ""
        if bit >= 8 and not (ident & (1 << (bit - 8))):
            continue
        tiles.append(f"drawbox=x={30+72*bit}:y=214:w=52:h=48:color=white:t=fill{check}")
    subprocess.run(["ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", ",".join(tiles),
                    "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=8",
                    "-c:v", "libx264", "-threads", "2", "-preset", "veryfast", "-crf", "17",
                    "-pix_fmt", "yuv420p", "-c:a", "aac", "-movflags", "+faststart", str(directory / f"s4-{ident}.mp4")], check=True)
