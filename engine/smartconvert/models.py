from datetime import datetime
from decimal import Decimal, InvalidOperation
from typing import Literal
from pydantic import BaseModel, ConfigDict, Field, field_validator, model_validator

class Strict(BaseModel):
    model_config = ConfigDict(extra='forbid')

class Selection(Strict):
    id: str = Field(min_length=1, max_length=100)
    sport: Literal['football'] = 'football'
    competition: str
    home: str
    away: str
    start: datetime
    event_id: str
    provenance: str
    period: Literal['full_time', 'first_half', 'extra_time']
    market: Literal['1X2', 'double_chance', 'dnb', 'totals', 'btts', 'asian_handicap', 'european_handicap']
    side: str
    line: str | None
    settlement: str | None
    odds: str

    @field_validator('start')
    @classmethod
    def aware(cls, v):
        if not v.tzinfo:
            raise ValueError('UTC offset required')
        return v

    @field_validator('line', 'odds')
    @classmethod
    def decimal_string(cls, v):
        if v is not None:
            try:
                if not Decimal(v).is_finite():
                    raise ValueError('finite exact decimal required')
            except InvalidOperation as exc:
                raise ValueError('invalid exact decimal') from exc
        return v

class Envelope(Strict):
    version: Literal['1'] = '1'
    request_id: str = Field(min_length=1, max_length=100)
    batch_id: str = Field(min_length=1, max_length=100)

class PreviewRequest(Envelope):
    source: str
    code: str = Field(min_length=1, max_length=16000)
    destinations: list[str] = Field(min_length=1, max_length=3)

class GenerateRequest(Envelope):
    destination: str
    selections: list[Selection] = Field(min_length=1, max_length=30)
    operation_id: str = Field(min_length=1, max_length=100)

class ParseRequest(Envelope):
    source: str
    code: str = Field(min_length=1, max_length=16000)

class AdapterHealth(Strict):
    id: str
    name: str
    status: Literal['mock', 'live', 'unavailable', 'disabled']
    health: Literal['healthy', 'degraded', 'unavailable']
    import_capable: bool
    export_capable: bool
    matching_capable: bool = False
    markets: list[str]
    region: str
    note: str

class HealthReply(Strict):
    version: Literal['1']
    adapters: list[AdapterHealth]

class MatchItem(Strict):
    original: Selection
    candidate: Selection | None
    decision: Literal['equivalent', 'review_required', 'unavailable', 'non_equivalent']
    confidence: float = Field(ge=0, le=100)
    components: dict[str, float]
    matched_fields: list[str]
    mismatched_fields: list[str]
    alternatives: list[dict]
    explanation: str
    provenance: str

class DestinationPreview(Strict):
    id: str
    name: str
    is_mock: bool
    items: list[MatchItem] = Field(min_length=1, max_length=30)

class PreviewReply(Strict):
    version: Literal['1']
    batch_id: str
    is_mock: bool
    original: list[Selection] = Field(min_length=1, max_length=30)
    destinations: list[DestinationPreview] = Field(min_length=1, max_length=3)

class GenerateReply(Strict):
    version: Literal['1']
    destination: str
    is_mock: bool
    status: Literal['verified', 'matched']
    code: str = Field(default='', max_length=16000)
    selections: list[Selection] = Field(default_factory=list, max_length=30)
    verified: bool
    selection_count: int = Field(ge=1, le=30)

    @model_validator(mode='after')
    def coherent_output(self):
        if not self.verified:
            raise ValueError('Successful output must be verified')
        if self.status == 'matched':
            if self.code or len(self.selections) != self.selection_count:
                raise ValueError('Matched output must contain the selections and no booking code')
        elif not self.code or self.selections or (self.is_mock != self.code.startswith('DEMO-')):
            raise ValueError('Code output must preserve the mock/live boundary')
        return self

class ParseReply(Strict):
    version: Literal['1']
    selections: list[Selection] = Field(min_length=1, max_length=30)
