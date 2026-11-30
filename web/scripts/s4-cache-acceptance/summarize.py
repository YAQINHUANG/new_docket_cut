"""Recompute cache classes and nearest-rank durations from the native Chromium record."""
from collections import defaultdict
from gzip import open as gzip_open
import json
from math import ceil
from pathlib import Path
import re
import sys
from playback_summary import summarize_window


def read(path):
    if not path.exists():
        with gzip_open(str(path) + '.gz', 'rt') as source:
            return json.load(source)
    return json.loads(path.read_text())


def target_span(packets, frame):
    """Lower bound from the previous key packet through the target in decode order."""
    start = None
    end = None
    for packet in packets:
        position, size = int(packet['pos']), int(packet['size'])
        if 'K' in packet['flags']:
            start = position
        end = position + size
        if round(float(packet['pts_time']) * 1_000_000) == frame * 40_000:
            return [start, end]
    raise ValueError(f'no source packet at frame {frame}')


def classification(observation, requests, span, path, frame, end):
    start = observation['start']
    # Include the requested video frame PTS, not the UI's rounded frame label.
    target_seconds = frame / 25
    buffered = any(
        video['pathname'] == path and any(begin <= target_seconds < finish for begin, finish in video['buffered'])
        for video in observation['before']
    )
    transfer = []
    for req in requests:
        if req['pathname'] != path or req['start'] > end or req['start'] + req.get('end', float('inf')) < start:
            continue
        match = re.match(r'bytes (\d+)-(\d+)', req.get('contentRange', ''))
        if not match and req.get('status') != 200:
            continue
        position = int(match[1]) if match else 0
        overlap_bytes = 0
        end_packet_ms = None
        for offset, length, _ in req['data']:
            timestamp = req['start'] + offset
            if start <= timestamp <= end:
                overlap_bytes += max(0, min(position + length, span[1]) - max(position, span[0]))
                if position < span[1] <= position + length:
                    end_packet_ms = round(timestamp - start, 2)
            position += length
        if overlap_bytes and not (req.get('diskCache') or req.get('servedFromCache')):
            transfer.append({'id': req['id'], 'targetSpanBytesDuringAction': overlap_bytes,
                             'requestOffsetMs': round(req['start'] - start, 2),
                             'headersOffsetMs': round(req['start'] + req['headers'] - start, 2),
                             'targetPacketEndOffsetMs': end_packet_ms})
    label = 'hit' if buffered and not transfer else 'miss' if transfer and not buffered else 'unknown'
    return label, buffered, transfer


def statistics(rows):
    times = sorted(row['visibleMs'] if row['visibleMs'] is not None else float('inf') for row in rows)
    result = {'n': len(rows), 'visible': sum(t != float('inf') for t in times),
              'timeout': sum(row['outcome'] == 'timeout' for row in rows),
              'incomplete': sum(row['outcome'] == 'incomplete' for row in rows),
              'within300': sum(t < 300 for t in times),
              'within1000': sum(t < 1000 for t in times),
              'withLoading': sum(row['loadingMs'] is not None for row in rows),
              'withLoadingOnFirstUpdate': sum(bool(row.get('loadingOnFirstUpdate')) for row in rows),
              'stillLoadingAfterFrame': sum(row.get('noticeAfterPresentation') is True for row in rows),
              'withRequestsDuringDrag': sum(bool(row['newMediaDuringDrag']) for row in rows)}
    for name, percentile in [('p50Ms', .5), ('p95Ms', .95), ('maxMs', 1)]:
        value = times[ceil(percentile * len(times)) - 1]
        result[name] = value if value != float('inf') else None
    return result


def overlap(row):
    a, b = row['beforeJob'], row['afterJob']
    if a['status'] == b['status'] == 'running' and a['id'] == b['id']:
        return 'export'
    if a['status'] not in ('running', 'pending') and b['status'] not in ('running', 'pending'):
        return 'idle'
    return 'partial'


def started_offset(request):
    match = re.fullmatch(r'bytes=(\d+)-\d*', request.get('range', ''))
    return int(match[1]) if match else None


def request_groups(observation, requests, stop, transfers):
    down, release = observation['down'], observation['start']
    old = next((video['pathname'] for video in observation['downBefore'] if video['active']), None)
    held_actions = [event for event in observation['events'] if down <= event['at'] < release and
                    event['event'] in ('currentTime write', 'active source', 'media.load()')]
    target = {transfer['id'] for transfer in transfers}
    result = {'oldInFlight': [], 'nativeOldContinuation': [], 'heldOtherStarts': [],
              'heldApplicationEvents': held_actions, 'cancelledAfterRelease': [],
              'releasedTargetStarts': [], 'releasedTargetTransfers': sorted(target), 'releasedOtherStarts': []}
    for index, req in enumerate(requests):
        start = req['start']
        if start > stop:
            continue
        end = start + req.get('end', float('inf'))
        if start < down and req['pathname'] == old and any(down <= start + t < release and size
                                                          for t, size, _ in req['data']):
            result['oldInFlight'].append(req['id'])
        if down <= start < release:
            offset = started_offset(req)
            predecessor = next((prior for prior in reversed(requests[:index]) if prior['pathname'] == old), None)
            previous_offset = started_offset(predecessor) if predecessor else None
            continued_old = (old is not None and req['pathname'] == old and not held_actions and
                             req['initiator'] == 'other' and offset is not None and offset > 0 and
                             previous_offset is not None and previous_offset < offset)
            result['nativeOldContinuation' if continued_old else 'heldOtherStarts'].append(req['id'])
        if release <= start:
            result['releasedTargetStarts' if req['id'] in target else 'releasedOtherStarts'].append(req['id'])
        if release <= end <= stop and req.get('cancelled'):
            result['cancelledAfterRelease'].append(req['id'])
    return result


def range_attribution(observation, requests, target_path, target_span, stop):
    down, release = observation['down'], observation['start']
    active = next((video for video in observation['downBefore'] if video['active']), {})
    grouped = {'held': [], 'preparation': []}
    for index, request in enumerate(requests):
        start = request['start']
        if not observation['armedAt'] <= start <= stop or start >= release:
            continue
        path = request['pathname']
        offset = started_offset(request)
        prior = next((row for row in reversed(requests[:index]) if row['pathname'] == path), None)
        prior_offset = started_offset(prior) if prior else None
        prior_bytes = sum(size for elapsed, size, _ in prior['data'] if prior['start'] + elapsed < start) if prior else 0
        byte_gap = offset - (prior_offset + prior_bytes) if prior_offset is not None and offset is not None else None
        events = [event for event in observation['events'] if event['pathname'] == path and
                  start - 260 <= event['at'] <= start]
        app = [event for event in events if event['event'] in ('currentTime write', 'active source', 'src attribute', 'media.load()')]
        native = [event for event in events if event['event'] in ('loadedmetadata', 'seeking', 'loadstart', 'suspend')]
        if request['initiator'] == 'script':
            inference = 'script-initiated'
        elif app:
            inference = 'application-action-nearby'
        elif request['initiator'] == 'other' and offset and prior and (native or (byte_gap is not None and abs(byte_gap) <= 32768)):
            inference = 'compatible-with-native-continuation'
        else:
            inference = 'unresolved'
        phase = 'held' if start >= down else 'preparation'
        grouped[phase].append({'id': request['id'], 'offsetMs': round(start - release, 2), 'path': path,
                               'isTargetPath': path == target_path, 'isOldActivePath': path == active.get('pathname'),
                               'oldActiveElement': active.get('element'), 'oldActiveGeneration': active.get('generation'),
                               'range': request.get('range'), 'firstByteInsideTargetSpan': bool(path == target_path and
                                   offset is not None and target_span[0] <= offset < target_span[1]),
                               'priorId': prior['id'] if prior else None, 'offsetFromPriorReceivedEnd': byte_gap,
                               'appEvents': app, 'nativeEvents': native, 'attribution': inference})
    return grouped


def calculate(directory):
    raw = read(directory / 'observations.json')
    packets = {entry['ident']: read(directory / f'packets-{entry["ident"]}.json')['packets'] for entry in raw['fixture']}
    output = {key: raw[key] for key in ['mode', 'gesture', 'browser', 'profile', 'deadlineMs', 'calibration', 'errors', 'jobs',
                                       'measurement', 'workerMode', 'workerStartup', 'workerCalibration', 'mediaCalibration',
                                       'workerThrottle', 'playbackBudget', 'cpuPlan'] if key in raw}
    continuity = raw.get('measurement') == 'foreground-continuity'
    if continuity:
        calibration = raw.get('mediaCalibration', {})
        calibration_request = next((req for req in raw['requests'] if req['pathname'] == calibration.get('path') and
                                    req.get('range') == 'bytes=0-65535' and req['start'] >= calibration['at'] - 15 and
                                    req['start'] < calibration['at'] + calibration['ms'] + 10), {})
        output['profileQualified'] = (calibration.get('status') == 206 and calibration.get('bytes') == 65536 and
                                      min(calibration.get('ms', 0), raw.get('calibration', {}).get('ms', 0)) >= 360 and
                                      bool(raw.get('workerCalibration')) == (raw['workerMode'] == 'default') and
                                      bool(calibration_request.get('fromServiceWorker')) == (raw['workerMode'] == 'default') and
                                      bool(calibration_request))
        output['mediaCalibrationRequest'] = calibration_request.get('id')
    output['rows'] = []
    classes = defaultdict(list)
    for source in raw['rows']:
        observed = source.get('observation', {})
        start = observed.get('start')
        frame = observed.get('correct')
        correct_ms = round(frame['visibleAt'] - start, 2) if frame and frame['width'] == 854 else None
        if start is None or observed.get('visibility') != 'visible':
            outcome = 'incomplete'
            correct_ms = None
        elif correct_ms is not None and correct_ms <= raw['deadlineMs']:
            outcome = 'visible'
        elif source['kind'] == 'range-pending':
            outcome = 'replaced-before-observation'
            correct_ms = None
        elif observed['atRead'] - start >= raw['deadlineMs']:
            outcome = 'timeout'
            correct_ms = None
        else:
            outcome = 'incomplete'
            correct_ms = None
        row = {key: source[key] for key in ['kind', 'load', 'ident', 'frame', 'pair', 'complexity', 'sample', 'sliderTime',
                                            'gesture', 'control', 'repeat'] if key in source}
        row['loadObserved'] = overlap(source) if 'afterJob' in source else 'incomplete'
        row['outcome'] = outcome
        row['visibleMs'] = correct_ms
        row['loadingMs'] = round(observed['notices'][0]['at'] - start, 2) if observed.get('notices') else None
        if start is not None and 'firstUpdateAt' in observed:
            row['firstUpdateMs'] = round(observed['firstUpdateAt'] - start, 2)
            # Both observations are taken in the same animation callback.
            row['loadingOnFirstUpdate'] = row['loadingMs'] is not None and abs(row['loadingMs'] - row['firstUpdateMs']) < 2
        if raw.get('mode') == 'm03':
            row['loadingOnFirstUpdate'] = observed.get('waitingOnFirstUpdate', False)
        if 'noticeAfterPresentation' in observed:
            row['noticeAfterPresentation'] = observed['noticeAfterPresentation']
        row['newMediaDuringDrag'] = []
        row['class'] = 'unknown'
        if start is not None:
            active = next((video for video in observed['before'] if video['active']), None)
            row['pairObserved'] = 'unproven' if active is None else 'same' if active['pathname'] == source['pathname'] else 'cross'
            if 'down' in observed:
                row['newMediaDuringDrag'] = [req['id'] for req in raw['requests'] if observed['down'] <= req['start'] < start]
                row['dragMs'] = round(start - observed['down'], 2)
            stop = observed['atRead'] if outcome == 'replaced-before-observation' else start + (
                correct_ms if correct_ms is not None else raw['deadlineMs'])
            span = target_span(packets[source['ident']], source['frame'])
            row['class'], row['bufferedAtRelease'], row['transfers'] = classification(
                observed, raw['requests'], span, source['pathname'], source['frame'], stop)
            row['targetPacketSpan'] = span
            if 'downBefore' in observed:
                row['requests'] = request_groups(observed, raw['requests'], stop, row['transfers'])
                if 'timelineRequests' in raw:
                    row['requests']['heldTimelineStarts'] = [req['id'] for req in raw['timelineRequests']
                                                             if observed['down'] <= req['start'] < start]
                if continuity:
                    row['rangeAttribution'] = range_attribution(observed, raw['requests'], source['pathname'], span, stop)
                    row['strictHeldNetwork'] = 'FAIL' if row['newMediaDuringDrag'] or row['requests']['heldTimelineStarts'] else 'PASS'
        output['rows'].append(row)
        is_scrub = row['kind'] in ('cold-candidate', 'warm-candidate', 'anchor')
        if is_scrub and row['class'] == 'miss':
            classes['miss-including-early'].append(row)
        if row['kind'] in ('cold-candidate', 'warm-candidate'):
            for key in [row['class'], f'{row["class"]}/{row["complexity"]}/{row.get("pairObserved", "unproven")}/{row["loadObserved"]}']:
                classes[key].append(row)
        elif row['kind'] == 'cold-open':
            classes['open/' + row['loadObserved']].append(row)
        elif row['kind'] == 'anchor':
            classes[f'early-anchor/{row["class"]}/{row.get("pairObserved", "unproven")}/{row["loadObserved"]}'].append(row)
        elif row['kind'] == 'preload-probe':
            classes['preload-probe/' + row['loadObserved']].append(row)
    output['statistics'] = {key: statistics(rows) for key, rows in sorted(classes.items())}
    output['playback'] = []
    for row in raw['playback']:
        if continuity:
            seen = overlap(row) if 'afterJob' in row else 'incomplete'
            window = summarize_window({**row, 'loadObserved': seen, 'profileQualified': output['profileQualified']})
            out_row = {key: row.get(key) for key in ['load', 'complexity', 'ident', 'repeat', 'workerBefore', 'workerAfter']}
            if 'arm' in row:
                out_row['arm'] = row['arm']
            output['playback'].append({**out_row,
                                       'loadObserved': seen, **window})
            continue
        a, b = row['start'], row['finish']
        comparable = a and b and a['visible'] and b['visible'] and not a['paused'] and not b['paused'] and a['pathname'] == b['pathname']
        output['playback'].append({
            'load': row['load'], 'loadObserved': overlap(row),
            'visibleAndPlaying': bool(comparable),
            'count': b['totalVideoFrames'] - a['totalVideoFrames'] if comparable else None,
            'dropped': b['droppedVideoFrames'] - a['droppedVideoFrames'] if comparable else None,
            'mediaSec': round(b['mediaTime'] - a['mediaTime'], 3) if comparable else None,
        })
        if raw.get('mode') == 'm03':
            expected = next(entry['pathname'] for entry in raw['fixture'] if entry['ident'] == row['ident'])
            samples = [a, *row['samples'], b]
            visible = all(sample and sample['visible'] and sample['pageVisibility'] == 'visible' and
                          not sample['paused'] and sample['pathname'] == expected for sample in samples)
            steps = [(next_sample['at'] - prev['at'], next_sample['presented'] > prev['presented'])
                     for prev, next_sample in zip(samples, samples[1:])
                     if prev and next_sample and prev['presented'] is not None and next_sample['presented'] is not None]
            output['playback'][-1].update(ident=row['ident'], complexity=row['complexity'], samples=len(samples),
                                           allExpectedVisible=visible,
                                           stalledSteps=sum(duration >= 100 and not advances for duration, advances in steps),
                                           wallSec=round((b['at'] - a['at']) / 1000, 3) if comparable else None)
    return output


def screenshot_proof(directory, raw):
    # The synthetic mark is in the unobstructed middle of the foreground video box.
    from PIL import Image

    result = []
    for row in raw['screenshots']:
        box = row['box']
        with Image.open(directory / row['file']) as screenshot:
            image = screenshot.convert('RGB')
            y = round(box['y'] + 235 / 480 * box['height'])
            levels = [image.getpixel((round(box['x'] + (47 + bit * 61) / 854 * box['width']), y))[0] for bit in range(13)]
            code = sum(2 ** bit for bit, level in enumerate(levels) if level > 175)
            actual = [code >> 10, code & 1023]
            result.append({'file': row['file'], 'levels': levels, 'actual': actual,
                           'expected': row['expected'], 'match': actual == row['expected']})
    return result


if __name__ == '__main__':
    directory = Path(sys.argv[1])
    summary = calculate(directory)
    if '--screenshots' in sys.argv[2:]:
        summary['screenshotProof'] = screenshot_proof(directory, read(directory / 'observations.json'))
    print(json.dumps(summary, indent=2, ensure_ascii=False))
