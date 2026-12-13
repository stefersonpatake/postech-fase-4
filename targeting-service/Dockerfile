FROM python:3.11-slim

ENV PYTHONDONTWRITEBYTECODE=1
ENV PYTHONUNBUFFERED=1

WORKDIR /app

# "upgrade" aplica as correções de segurança publicadas depois da imagem base.
RUN apt-get update && apt-get upgrade -y \
    && apt-get install -y --no-install-recommends postgresql-client \
    && rm -rf /var/lib/apt/lists/*

COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

COPY entrypoint.sh .
RUN chmod +x entrypoint.sh

COPY app.py telemetry.py ./
COPY db/ ./db/

# Processo sem privilégios de root dentro do container.
RUN useradd --system --uid 10001 --no-create-home app
USER app

EXPOSE 8003

ENTRYPOINT ["sh", "./entrypoint.sh"]
