import hmac
import os
from fastapi import Depends, FastAPI, Header, HTTPException, Request
from fastapi.responses import JSONResponse
from .models import PreviewRequest, GenerateRequest, ParseRequest, HealthReply, PreviewReply, GenerateReply, ParseReply
from .adapters import adapter, health
from .matching import match

if len(os.getenv('ENGINE_SECRET', '')) < 32:
    raise RuntimeError('ENGINE_SECRET must contain at least 32 characters')

app = FastAPI(title='SmartConvert private engine', version='1', docs_url=None, redoc_url=None)

@app.middleware('http')
async def bounded_request(request: Request, call_next):
    size = request.headers.get('content-length', '0')
    if not size.isdigit() or int(size) > 131072:
        return JSONResponse({'error': 'BODY_TOO_LARGE'}, status_code=413)
    # Also bound chunked requests, rather than trusting Content-Length.
    chunks = []
    total = 0
    async for chunk in request.stream():
        total += len(chunk)
        if total > 131072:
            return JSONResponse({'error': 'BODY_TOO_LARGE'}, status_code=413)
        chunks.append(chunk)
    request._body = b''.join(chunks)
    return await call_next(request)

def authenticate(authorization: str = Header(default='')):
    if not hmac.compare_digest(authorization, 'Bearer ' + os.environ['ENGINE_SECRET']):
        raise HTTPException(401, 'SERVICE_AUTH_REQUIRED')

@app.exception_handler(ValueError)
async def value_error(request, exc):
    error = str(exc)
    if error not in {'ADAPTER_UNAVAILABLE', 'INVALID_BOOKING_CODE', 'VERIFICATION_FAILED', 'MEANING_CHANGED',
                     'IMPORT_UNAVAILABLE', 'EXPORT_UNAVAILABLE', 'MIXED_ADAPTER_MODES'}:
        error = 'INVALID_REQUEST'
    return JSONResponse({'error': error, 'version': '1'}, status_code=422)

@app.get('/healthz')
def liveness():
    return {'status': 'ok', 'version': '1'}

@app.get('/internal/v1/health', response_model=HealthReply, dependencies=[Depends(authenticate)])
def capabilities():
    return {'version': '1', 'adapters': health()}

@app.post('/internal/v1/parse', response_model=ParseReply, dependencies=[Depends(authenticate)])
def parse(req: ParseRequest):
    if not adapter(req.source).import_capable:
        raise ValueError('IMPORT_UNAVAILABLE')
    return {'version': '1', 'selections': [s.model_dump(mode='json') for s in adapter(req.source).parse_code(req.code)]}

@app.post('/internal/v1/preview', response_model=PreviewReply, dependencies=[Depends(authenticate)])
def preview(req: PreviewRequest):
    if len(set(req.destinations)) != len(req.destinations) or req.source in req.destinations:
        raise ValueError('INVALID_REQUEST')
    source = adapter(req.source)
    if not source.import_capable:
        raise ValueError('IMPORT_UNAVAILABLE')
    original = source.parse_code(req.code)
    destinations = []
    for identifier in req.destinations:
        target = adapter(identifier)
        if not target.matching_capable:
            raise ValueError('ADAPTER_UNAVAILABLE')
        if (source.status == 'mock') != (target.status == 'mock'):
            raise ValueError('MIXED_ADAPTER_MODES')
        items = [match(s, target.find_candidates(s)) for s in original]
        destinations.append({'id': identifier, 'name': identifier.replace('-', ' ').title(), 'is_mock': target.status == 'mock', 'items': items})
    return {'version': '1', 'batch_id': req.batch_id, 'is_mock': source.status == 'mock', 'original': [s.model_dump(mode='json') for s in original], 'destinations': destinations}

@app.post('/internal/v1/generate', response_model=GenerateReply, dependencies=[Depends(authenticate)])
def generate(req: GenerateRequest):
    target = adapter(req.destination)
    # Go supplies only saved candidates accepted in a server-owned review receipt.
    # Current fixture availability is rechecked, including immutable settlement meaning.
    for s in req.selections:
        if not s.provenance.startswith(req.destination):
            raise ValueError('MEANING_CHANGED')
    if not target.export_capable:
        if not target.matching_capable:
            raise ValueError('EXPORT_UNAVAILABLE')
        # Recheck matches against current destination data. Never invent an output code.
        for s in req.selections:
            item = match(s, target.find_candidates(s))
            if item['decision'] not in {'equivalent', 'review_required'} or item['mismatched_fields']:
                raise ValueError('MEANING_CHANGED')
        return {'version': '1', 'destination': req.destination, 'is_mock': target.status == 'mock',
                'status': 'matched', 'code': '', 'verified': True, 'selections': req.selections,
                'selection_count': len(req.selections)}
    code = target.generate_code(req.selections, req.operation_id)
    return {'version': '1', 'destination': req.destination, 'is_mock': target.status == 'mock', 'status': 'verified',
            'code': code, 'verified': True, 'selection_count': len(req.selections)}
