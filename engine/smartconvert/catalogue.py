"""Investigated brands are not installed or supported adapters.

Only an individually implemented, authorized, live-tested adapter may replace
an unavailable entry. A brand name or administrator toggle is not verification.
Research and acceptance requirements: docs/BOOKMAKER_INTEGRATIONS.md.
"""
BOOKMAKERS = (
    ('football-com', 'Football.com'), ('bet9ja', 'Bet9ja'),
    ('sportybet', 'SportyBet'), ('1xbet', '1xBet'), ('betking', 'BetKing'),
    ('msport', 'MSport'), ('betway', 'Betway'), ('bet365', 'Bet365'),
)

def unavailable_bookmakers():
    return [dict(id=identifier, name=name, status='unavailable', health='unavailable',
                 import_capable=False, export_capable=False, matching_capable=False,
                 markets=[], region='unconfigured',
                 note='Not integrated. Authorized access and live conversion verification are required.')
            for identifier, name in BOOKMAKERS]
