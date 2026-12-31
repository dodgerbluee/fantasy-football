# Chopper Crashers draft board

Live Sleeper companion for Chopper Crashers (10-team 2QB). Formula grades from keeper + season CSVs. Optional Gemma overlay via Ollama.

## Local

```sh
cp .env.example .env
./dev.sh
```

UI: http://localhost:5173 · API: http://localhost:8791

## Homelab

GitHub Actions publishes `ghcr.io/dodgerbluee/fantasy-football:dev` on push to `main`. The "Promote to latest" workflow releases it as `latest`.

```sh
cp .env.example .env
docker compose pull
docker compose up -d
```

Or build on the box: `docker compose up -d --build`.

Point `OLLAMA_URL` at your LAN Gemma host. Default is `http://192.168.69.7:11434/api/generate`.
