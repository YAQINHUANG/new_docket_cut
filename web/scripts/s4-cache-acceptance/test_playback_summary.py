from copy import deepcopy
import unittest

from playback_summary import summarize_window


def snapshot(at, count):
    return {'at': at, 'element': 1, 'generation': 4, 'path': '/files/proxy/1_480.mp4',
            'visible': True, 'pageVisibility': 'visible', 'paused': False, 'seeking': False, 'rate': 1,
            'readyState': 4, 'totalVideoFrames': count, 'droppedVideoFrames': 0, 'mediaTime': count / 25}


def window():
    return {'expectedPath': '/files/proxy/1_480.mp4', 'load': 'idle', 'loadObserved': 'idle', 'profileQualified': True,
            'continuity': {'done': True, 'clickAt': 50, 'start': snapshot(100, 0), 'finish': snapshot(900, 20),
                           'budget': {'windowMs': 800, 'startupMs': 5000, 'maxGapMs': 600},
                           'samples': [{'at': at, 'video': snapshot(at, count)} for at, count in [(300, 5), (500, 10), (700, 15)]],
                           'frames': [dict(snapshot(at, count), count=count) for at, count in [(240, 3), (420, 8), (610, 12), (800, 17)]],
                           'events': []}}


class PlaybackSummaryTest(unittest.TestCase):
    def test_counts_only_complete_forward_playback(self):
        row = window()
        self.assertEqual(summarize_window(row)['verdict'], 'PASS')
        row['continuity']['finish']['droppedVideoFrames'] = 3
        result = summarize_window(row)
        self.assertEqual((result['verdict'], result['dropped'], result['count']), ('FAIL', 3, 20))

    def test_rejects_different_element_and_same_path_new_load(self):
        for key, reason in [('element', 'element-switch'), ('generation', 'load-generation')]:
            with self.subTest(key=key):
                row = window()
                row['continuity']['samples'][1]['video'][key] += 1
                outcome = summarize_window(row)
                self.assertEqual(outcome['verdict'], 'INCOMPARABLE')
                self.assertIn(reason, outcome['reasons'])
                self.assertIsNone(outcome['count'])
                self.assertEqual(outcome['rawDelta']['total'], 20)

    def test_detects_transitions_completely_between_samples(self):
        transitions = {'pause': 'paused', 'waiting': 'waiting', 'seeking': 'seek', 'active changed': 'element-switch',
                       'loadstart': 'load-generation', 'visibilitychange': 'visibility-change'}
        row = window()
        for event, reason in transitions.items():
            with self.subTest(event=event):
                scenario = deepcopy(row)
                scenario['continuity']['events'].append({'at': 340, 'type': event})
                result = summarize_window(scenario)
                self.assertEqual((result['verdict'], result['reasons']), ('INCOMPARABLE', [reason]))

    def test_preserves_counter_reset_and_rejects_short_window(self):
        row = window()
        row['continuity']['samples'][-1]['video']['totalVideoFrames'] = 1
        row['continuity']['finish']['at'] -= 40
        result = summarize_window(row)
        self.assertEqual(result['reasons'], ['counter-reset', 'window-budget'])
        self.assertEqual(result['rawDelta'], {'total': 20, 'dropped': 0})

    def test_requires_actual_presentation_and_calibrated_profile(self):
        row = window()
        row['profileQualified'] = False
        row['continuity']['frames'] = []
        self.assertEqual(summarize_window(row)['reasons'], ['network-profile-unqualified', 'no-continuous-presentation'])

    def test_keeps_incomplete_attempt(self):
        self.assertEqual(summarize_window({'setupIssue': 'anchor-unverified'}),
                         {'verdict': 'INCOMPARABLE', 'reasons': ['anchor-unverified']})

    def test_distinguishes_edge_controls_and_picture_obstruction(self):
        row = window()
        trace = row['continuity']
        trace['budget'].update(exposure=True, exposureMaxCostMs=35)
        bounds = [0, 0, 400, 300]
        for state in [trace['start'], trace['finish'], *(sample['video'] for sample in trace['samples'])]:
            state['bounds'] = bounds
        row['exposure'] = {'initial': {'visible': True, 'bounds': bounds},
                           'before': {'hits': [{'region': 'edge', 'kind': 'control'}]},
                           'samples': [{'at': at, 'costMs': 1, 'hits': [{'region': 'core', 'kind': 'video'} for _ in range(5)]}
                                       for at in [300, 700]]}
        self.assertEqual(summarize_window(row)['verdict'], 'PASS')
        row['exposure']['samples'][1]['hits'][1]['kind'] = 'ui-cover'
        result = summarize_window(row)
        self.assertEqual(result['reasons'], ['picture-covered-by-ui'])
        self.assertEqual(result['rawDelta'], {'total': 20, 'dropped': 0})
        self.assertIsNone(result['count'])
        row['exposure']['samples'][1]['hits'][1]['kind'] = 'control'
        self.assertEqual(summarize_window(row)['reasons'], ['control-over-picture-core'])
