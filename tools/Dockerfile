# Python 3.11 tooling image with the Docker CLI so the harness can drive docker compose.
FROM docker:27.3.1-cli AS docker-cli
FROM docker/compose-bin:v2.29.7 AS compose

FROM python:3.11.11-slim-bookworm
COPY --from=docker-cli /usr/local/bin/docker /usr/local/bin/docker
COPY --from=compose /docker-compose /usr/local/lib/docker/cli-plugins/docker-compose
COPY requirements.txt /tmp/requirements.txt
RUN pip install --no-cache-dir -r /tmp/requirements.txt
ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1
