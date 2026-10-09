"""Deterministic semantic matching. Scores are compatibility heuristics, not probabilities."""
import os
import re
import unicodedata
from decimal import Decimal
from rapidfuzz.fuzz import ratio
from .models import Selection

ALIASES = {'manchester utd': 'manchester united', 'man utd': 'manchester united', 'man united': 'manchester united', 'spurs': 'tottenham hotspur', 'epl': 'premier league'}
SUPPORTED = {'1X2', 'double_chance', 'dnb', 'totals', 'btts', 'asian_handicap', 'european_handicap', 'correct_score', 'team_totals', 'corners', 'cards', 'player'}

def normalize(name: str) -> str:
    name = ''.join(c for c in unicodedata.normalize('NFKD', name.casefold()) if not unicodedata.combining(c))
    name = re.sub(r'[^\w\s]', ' ', name)
    name = re.sub(r'\b(fc|sc|afc)\b', '', name)
    name = ' '.join(name.split())
    return ALIASES.get(name, name)

def qualifiers(name: str) -> set[str]:
    # U21/Women/B/Reserves identify a different team and are never stripped.
    return set(re.findall(r'\b(?:u\d{2}|women|ladies|men|reserves|reserve|b|ii)\b', normalize(name)))

def compare(a: Selection, b: Selection) -> dict:
    mismatches, matched = [], []
    for field in ['sport', 'period', 'market', 'side', 'settlement', 'subject', 'statistic']:
        av, bv = getattr(a, field), getattr(b, field)
        if av != bv or (field == 'settlement' and not av):
            mismatches.append(field)
        else:
            matched.append(field)
    same_line = (a.line is None and b.line is None) or (a.line is not None and b.line is not None and Decimal(a.line) == Decimal(b.line))
    (matched if same_line else mismatches).append('line')
    if a.market not in SUPPORTED:
        mismatches.append('unsupported_market')
    for field in ['home', 'away']:
        if qualifiers(getattr(a, field)) != qualifiers(getattr(b, field)):
            mismatches.append(field + '_identity')
    if abs((a.start - b.start).total_seconds()) > int(os.getenv('EVENT_TOLERANCE_SECONDS', '300')):
        mismatches.append('start_time')
    else:
        matched.append('start_time')
    names = min(ratio(normalize(a.home), normalize(b.home)), ratio(normalize(a.away), normalize(b.away)))
    competition = ratio(normalize(a.competition), normalize(b.competition))
    if competition < 95:
        mismatches.append('competition')
    if ratio(normalize(a.home), normalize(b.away)) > names and ratio(normalize(a.away), normalize(b.home)) > names:
        mismatches.append('home_away_orientation')
    score = round(names * .85 + competition * .15, 1)
    high = float(os.getenv('HIGH_CONFIDENCE', '97'))
    review = float(os.getenv('REVIEW_CONFIDENCE', '80'))
    decision = 'non_equivalent' if mismatches else ('equivalent' if score >= high else ('review_required' if score >= review else 'unavailable'))
    if decision == 'equivalent':
        matched += ['home', 'away', 'competition']
    return {'original': a.model_dump(mode='json'), 'candidate': b.model_dump(mode='json'), 'decision': decision, 'confidence': score, 'confidence_band': ('NOT_FOUND' if decision == 'non_equivalent' else 'EXACT' if score == 100 else 'HIGH' if decision == 'equivalent' else 'MEDIUM' if decision == 'review_required' else 'LOW'),
            'components': {'participants': round(names, 1), 'competition': round(competition, 1)}, 'matched_fields': matched,
            'mismatched_fields': mismatches, 'alternatives': [],
            'explanation': ('Meaning differs: ' + ', '.join(mismatches) + '. This selection cannot be accepted.' if mismatches else
                            'Participants, event time and settlement meaning agree.' if decision == 'equivalent' else
                            'Participant spelling needs your review; market meaning and event time agree.' if decision == 'review_required' else
                            'No sufficiently similar event is available.'), 'provenance': b.provenance}

def match(a: Selection, candidates: list[Selection]) -> dict:
    if not candidates:
        return {'original': a.model_dump(mode='json'), 'candidate': None, 'decision': 'unavailable', 'confidence': 0, 'confidence_band': 'NOT_FOUND',
                'components': {}, 'matched_fields': [], 'mismatched_fields': ['availability'], 'alternatives': [],
                'explanation': 'This destination does not offer the selection.', 'provenance': a.provenance}
    results = sorted((compare(a, b) for b in candidates), key=lambda x: (x['decision'] != 'non_equivalent', x['confidence']), reverse=True)
    best = results[0]
    if len(results) > 1 and best['decision'] == 'equivalent' and results[1]['decision'] != 'non_equivalent' and best['confidence'] - results[1]['confidence'] < 5:
        best['decision'] = 'review_required'
        best['confidence_band'] = 'MEDIUM'
        best['explanation'] = 'Two event candidates are too similar. Review event identity before accepting.'
    return best
