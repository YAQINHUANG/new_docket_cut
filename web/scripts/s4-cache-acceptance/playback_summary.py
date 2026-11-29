"""Qualify complete foreground windows before accepting frame counter deltas."""


_INTERRUPTS = {
    'active changed': 'element-switch',
    'active deselected': 'element-switch',
    'element detached': 'element-switch',
    'source attribute': 'load-generation',
    'loadstart': 'load-generation',
    'emptied': 'load-generation',
    'media.load()': 'load-generation',
    'pause': 'paused',
    'waiting': 'waiting',
    'seeking': 'seek',
    'seeked': 'seek',
    'visibilitychange': 'visibility-change',
    'pagehide': 'visibility-change',
    'controllerchange': 'worker-changed',
    'ratechange': 'rate-change',
    'ended': 'ended',
    'abort': 'aborted',
    'error': 'media-error',
}


def exposure_reasons(row):
    trace = row['continuity']
    seen = row.get('exposure', {})
    start, finish = trace['start']['at'], trace['finish']['at']
    samples = [sample for sample in seen.get('samples', []) if start <= sample['at'] <= finish]
    times = [start, *(sample['at'] for sample in samples), finish]
    gap = max(b - a for a, b in zip(times, times[1:]))
    cost = max((sample['costMs'] for sample in samples), default=0)
    bounds = seen.get('initial', {}).get('bounds')
    states = [trace['start'], *(sample['video'] for sample in trace['samples']), trace['finish']]
    reasons = set()
    if not seen.get('initial', {}).get('visible'):
        reasons.add('picture-not-visible')
    if not bounds or any(state and (not state.get('bounds') or
                                     any(abs(a - b) > 2 for a, b in zip(state['bounds'], bounds))) for state in states):
        reasons.add('picture-geometry-unverified')
    if not samples or gap > trace['budget']['maxGapMs']:
        reasons.add('picture-probe-gap')
    if cost > trace['budget']['exposureMaxCostMs']:
        reasons.add('picture-probe-over-budget')
    for sample in samples:
        kinds = [point['kind'] for point in sample['hits'] if point['region'] == 'core']
        if 'ui-cover' in kinds:
            reasons.add('picture-covered-by-ui')
        if 'control' in kinds:
            reasons.add('control-over-picture-core')
        if len(kinds) != 5 or any(kind not in ('video', 'ui-cover', 'control') for kind in kinds):
            reasons.add('picture-hit-unverified')
    return reasons, {'samples': len(samples), 'maxGapMs': round(gap, 2), 'maxCostMs': round(cost, 2),
                     'baselineEdgeHits': [point['kind'] for point in seen.get('before', {}).get('hits', []) if point['region'] == 'edge']}


def export_cpu_evidence(row):
    observed = row.get('exportCpu', {})
    a, b = observed.get('before'), observed.get('after')
    expected = [observed['pinned']] if row['arm'] == 'one-cpu' else observed.get('encoder', {}).get('mask', {}).get('allowed')
    if not a or not b or b['at'] <= a['at'] or b['ticks'] < a['ticks']:
        return None, False
    cores = (b['ticks'] - a['ticks']) / observed['clockTicks'] / ((b['at'] - a['at']) / 1000)
    return round(cores, 3), bool(expected and a['allowed'] == b['allowed'] == expected and min(a['threads'], b['threads']) > 1)


def summarize_window(row):
    trace = row.get('continuity')
    if not trace or not trace.get('start') or not trace.get('finish'):
        return {'verdict': 'INCOMPARABLE', 'reasons': [row.get('setupIssue') or 'startup-or-capture-incomplete']}
    start, end = trace['start'], trace['finish']
    wall_ms = end['at'] - start['at']
    budget = trace['budget']
    frames = trace['frames']
    reasons = set()
    exposure = {}
    if budget.get('exposure'):
        uncovered, evidence = exposure_reasons(row)
        reasons.update(uncovered)
        exposure = {'exposure': evidence}
    cpu = {}
    if 'arm' in row:
        mean_cores, verified = export_cpu_evidence(row)
        if not verified:
            reasons.add('export-affinity-unverified')
        cpu = {'meanExportCores': mean_cores, 'exportAffinityVerified': verified}
    if row.get('setupIssue'):
        reasons.add(row['setupIssue'])
    if not row['profileQualified']:
        reasons.add('network-profile-unqualified')
    if not trace.get('done') or not budget['windowMs'] <= wall_ms <= budget['windowMs'] + budget['maxGapMs']:
        reasons.add('window-budget')
    if trace['clickAt'] is None or not 0 <= start['at'] - trace['clickAt'] <= budget['startupMs']:
        reasons.add('startup-budget')
    if row.get('workerBefore') != row.get('workerAfter'):
        reasons.add('worker-changed')
    if row.get('loadObserved') != row['load']:
        reasons.add('export-overlap')
    for event in trace['events']:
        if start['at'] <= event['at'] <= end['at'] and event['type'] in _INTERRUPTS:
            reasons.add(_INTERRUPTS[event['type']])
    prev = start
    last_progress = start['at']
    drop_steps = []
    for sample in [*trace['samples'], {'at': end['at'], 'video': end}]:
        video = sample['video']
        if not video:
            reasons.add('element-missing')
            continue
        if video['at'] - prev['at'] > budget['maxGapMs']:
            reasons.add('sample-gap')
        if video['element'] != start['element']:
            reasons.add('element-switch')
        elif video['generation'] != start['generation']:
            reasons.add('load-generation')
        if video['path'] != row['expectedPath']:
            reasons.add('unexpected-source')
        if not video['visible'] or video['pageVisibility'] != 'visible':
            reasons.add('hidden')
        if video['paused'] or video['seeking'] or video['rate'] != 1 or video['readyState'] < 2:
            reasons.add('media-not-playing')
        if (video['totalVideoFrames'] < prev['totalVideoFrames'] or
                video['droppedVideoFrames'] < prev['droppedVideoFrames'] or
                video['droppedVideoFrames'] > video['totalVideoFrames']):
            reasons.add('counter-reset')
        if video['droppedVideoFrames'] > prev['droppedVideoFrames']:
            drop_steps.append({'fromMs': round(prev['at'] - start['at'], 2), 'toMs': round(video['at'] - start['at'], 2),
                               'drops': video['droppedVideoFrames'] - prev['droppedVideoFrames'], 'readyState': video['readyState']})
        if video['mediaTime'] < prev['mediaTime'] - 0.001:
            reasons.add('time-backward')
        if video['mediaTime'] > prev['mediaTime'] + 0.001:
            last_progress = video['at']
        elif video['at'] - last_progress > budget['maxGapMs']:
            reasons.add('no-media-progress')
        prev = video
    if (start['path'] != row['expectedPath'] or not start['visible'] or start['paused'] or start['seeking'] or
            start['rate'] != 1 or start['readyState'] < 2):
        reasons.add('unexpected-start')
    if any(frame['path'] != row['expectedPath'] or frame['element'] != start['element'] or
           frame['generation'] != start['generation'] for frame in frames):
        reasons.add('presentation-identity')
    if any(b['count'] <= a['count'] or b['mediaTime'] < a['mediaTime'] for a, b in zip(frames, frames[1:])):
        reasons.add('presentation-reset')
    timestamps = [start['at'], *(frame['at'] for frame in frames), end['at']]
    gaps = [b - a for a, b in zip(timestamps, timestamps[1:])]
    if len(frames) < 2 or not frames[-1]['mediaTime'] > frames[0]['mediaTime'] or max(gaps) > budget['maxGapMs']:
        reasons.add('no-continuous-presentation')
    count = end['totalVideoFrames'] - start['totalVideoFrames']
    dropped = end['droppedVideoFrames'] - start['droppedVideoFrames']
    media_sec = end['mediaTime'] - start['mediaTime']
    if count < 1 or dropped > count or media_sec <= 0:
        reasons.add('no-forward-count')
    raw_delta = {'total': count, 'dropped': dropped}
    return {'verdict': 'INCOMPARABLE' if reasons else 'FAIL' if dropped else 'PASS', 'reasons': sorted(reasons),
            'startElement': start['element'], 'startGeneration': start['generation'],
            'wallMs': round(wall_ms, 2), 'mediaSec': round(media_sec, 3), 'rawDelta': raw_delta,
            'dropped': dropped if not reasons else None, 'count': count if not reasons else None,
            'maxCallbackGapMs': round(max(gaps), 2), 'samples': len(trace['samples']), 'presentations': len(frames),
            'dropSteps': drop_steps, **exposure, **cpu}
