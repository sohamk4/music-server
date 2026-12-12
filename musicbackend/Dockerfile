# ---------- Stage 1: build ----------
FROM python:3.12-slim AS builder

COPY --from=ghcr.io/astral-sh/uv:0.5.13 /uv /uvx /bin/

# uv runtime config: no bytecode, copy not link (survives to next stage)
ENV UV_COMPILE_BYTECODE=1 \
    UV_LINK_MODE=copy \
    UV_PYTHON_DOWNLOADS=never

WORKDIR /app

# 1) Install deps first (cache-friendly: only re-runs when lock changes)
COPY pyproject.toml uv.lock README.md ./
RUN --mount=type=cache,target=/root/.cache/uv \
    uv sync --frozen --no-install-project --no-dev

# 2) Copy source + install project
COPY src ./src
COPY protos ./protos
RUN --mount=type=cache,target=/root/.cache/uv \
    uv sync --frozen --no-dev

# ---------- Stage 2: runtime ----------
FROM python:3.12-slim AS runtime

# Non-root user
RUN groupadd --system --gid 1000 app \
 && useradd  --system --uid 1000 --gid app --create-home app

WORKDIR /app

# Copy the prepared venv + source from builder
COPY --from=builder --chown=app:app /app/.venv /app/.venv
COPY --from=builder --chown=app:app /app/src   /app/src

# Make the venv the active python & make `src/` importable
ENV PATH="/app/.venv/bin:$PATH" \
    PYTHONPATH="/app/src" \
    PYTHONUNBUFFERED=1 \
    PYTHONDONTWRITEBYTECODE=1

USER app

# gRPC port
EXPOSE 50051

# Healthcheck: gRPC does not do well with `nc`; use a tiny python probe.
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD python -c "import socket,sys; s=socket.socket(); s.settimeout(3); \
      sys.exit(0 if s.connect_ex(('127.0.0.1',50051))==0 else 1)"

# Entry point
CMD ["python", "-m", "musicbackend.music_server"]