FROM python:3.12-slim-bookworm
WORKDIR /app
COPY engine/requirements.txt /app/requirements.txt
RUN pip install --no-cache-dir -r requirements.txt && useradd --uid 10001 --create-home engine
COPY engine/smartconvert /app/smartconvert
USER 10001:10001
ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1
HEALTHCHECK --interval=30s --timeout=5s CMD python -c "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8091/healthz',timeout=3)"
CMD ["uvicorn", "smartconvert.app:app", "--host", "0.0.0.0", "--port", "8091", "--no-access-log", "--limit-concurrency", "32"]
