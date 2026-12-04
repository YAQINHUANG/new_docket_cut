"""Build moving synthetic fixtures with source and frame codes at known pixels."""
from pathlib import Path
import subprocess
import sys

directory = Path(sys.argv[1])
directory.mkdir()
for ident in range(1, 6):
    duration = 24 if ident < 5 else 60
    filters = [f'testsrc2=s=854x480:r=25:d={duration}']
    if ident >= 3:
        filters.append(f'noise=alls={44 if ident < 5 else 25}:allf=t+u:all_seed={120 + ident}')
    if ident < 5:
        filters.append('drawbox=x=18:y=210:w=808:h=55:color=black:t=fill')
        for bit in range(13):
            if bit >= 10 and not ident & (1 << (bit - 10)):
                continue
            condition = f":enable='bitand(n,{1 << bit})'" if bit < 10 else ''
            filters.append(f'drawbox=x={25 + 61 * bit}:y=216:w=45:h=40:color=white:t=fill{condition}')
    subprocess.run([
        'ffmpeg', '-nostdin', '-v', 'error', '-f', 'lavfi', '-i', ','.join(filters),
        '-f', 'lavfi', '-i', f'sine=frequency={350 + 50 * ident}:sample_rate=48000:duration={duration}',
        '-c:v', 'libx264', '-threads', '2', '-preset', 'veryfast', '-crf', '19',
        '-pix_fmt', 'yuv420p', '-c:a', 'aac', '-movflags', '+faststart', str(directory / f's4-{ident}.mp4'),
    ], check=True)
