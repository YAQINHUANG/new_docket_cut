"""Copy the exact two ready synthetic projects from a stopped diagnostic setup."""
import shutil
import sqlite3
import sys
from pathlib import Path


origin, run = (Path(path).resolve(strict=True) for path in sys.argv[1:])
assert origin != run and (origin / 'identity.txt').is_file()
assert not any((run / 'data').iterdir())
old = origin / 'data'
new = run / 'data'
paths = ['path', 'proxy_path', 'proxy480', 'strip_dir', 'waveform_path']
expected = [(1, 1, 'ready'), (2, 1, 'ready'), (3, 1, 'ready'), (4, 1, 'ready'), (5, 2, 'ready')]
with sqlite3.connect((old / 'app.db').as_uri() + '?mode=ro&immutable=1', uri=True) as source:
    assert source.execute('SELECT id, name FROM projects ORDER BY id').fetchall() == [
        (1, 'S4 preview cache evidence'), (2, 'S4 concurrent synthetic export')]
    assert source.execute('SELECT id, project_id, status FROM sources ORDER BY id').fetchall() == expected
    assert all(Path(path).is_relative_to(old) for row in source.execute(f'SELECT {", ".join(paths)} FROM sources')
               for path in row if path)
    for subdir in ('file_frames', 'frames', 'proxy', 'strip', 'uploads', 'waveform'):
        shutil.copytree(old / subdir, new / subdir)
    with sqlite3.connect(new / 'app.db') as copy:
        source.backup(copy)
        for column in paths:
            copy.execute(f'UPDATE sources SET {column} = replace({column}, ?, ?)', (str(old), str(new)))
print('Copied two previously imported synthetic projects into the isolated runner')
