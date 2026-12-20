# station-mini2-panel

Лёгкая веб-панель состояния для Яндекс Станции Мини 2 (и похожих колонок на Quasar):
память, флеш-память, температура, громкость, плееры, сервисы и крупнейшие процессы.
Колонка остаётся лёгкой — маленький агент отдаёт телеметрию по read-only HTTP API
(`GET /api/metrics`), а панель опрашивает его раз в 2 секунды и хранит последний снимок
и короткую историю для графиков. Дополнительно поддерживается push-режим (`POST /api/ingest`,
в т.ч. на несколько панелей сразу).

![Панель состояния Станции Мини 2](docs/screenshot.png)

## Что показывает

- **Память** — доступно/занято, кэш, буферы и график доступной памяти за 10 минут.
- **Температура** — `soc_thermal` на 7-сегментном LED-табло, шкала «норма / тепло / горячо», график.
- **Хранилище** — `/data` и `/tmp`: свободное место, занятость, предупреждение, когда флеш почти заполнен.
- **Звук** — уровень громкости 0–20 (как шаги колонки), mute, активный источник и громкость Soloist.
- **Сейчас играет** — трек, исполнитель, альбом, обложка и источник (Spotify или Яндекс Музыка);
  на паузе трек остаётся с пометкой «пауза». Название и исполнитель берутся из логов Soloist и `maind`,
  обложка — из публичных API Яндекс Музыки и Spotify (с кэшем по треку).
- **Сервисы** — статусы и RSS сервисов колонки, крупнейшие процессы по памяти.
- **Кольцо состояния** — 6 зон, как у кольца колонки: ОЗУ, диск, температура, звук, сеть, сервисы.
  Клик по зоне прокручивает к нужному блоку.
- **Состояния** — загрузка, пустой экран с подсказкой, «колонка не на связи», «сервер недоступен», демо-режим.

Интерфейс на русском, адаптивный: от телефона до широкого монитора.

## Быстрый старт (демо, без колонки)

Нужны Go 1.24+ и Node.js 20+.

```bash
cd web
npm install
npm run build
cd ..
go run ./cmd/server --demo
```

Откройте <http://localhost:8080>. Сервер сам генерирует правдоподобные данные Станции Мини 2
и заполняет историю за последние 10 минут.

### Разработка интерфейса

Запустите Go-сервер в демо-режиме (`go run ./cmd/server --demo`) и отдельно Vite:

```bash
cd web
npm run dev
```

Vite отдаёт интерфейс на <http://localhost:5173> и проксирует `/api` на `127.0.0.1:8080`.

## Режим с колонкой

Агент на колонке отдаёт `GET http://<IP колонки>:8081/api/metrics` (Bearer-токен), панель сама
опрашивает его раз в 2 секунды:

```powershell
$env:PANEL_TOKEN="секретный-токен"
go run ./cmd/server --addr 127.0.0.1:8080 --source http://192.168.1.60:8081/api/metrics
```

Или соберите бинарник:

```powershell
go build -o bin/station-mini2-panel ./cmd/server
$env:PANEL_TOKEN="секретный-токен"
.\bin\station-mini2-panel.exe --addr 127.0.0.1:8080 --source http://192.168.1.60:8081/api/metrics
```

Несколько панелей (например, домашний сервер и локальная машина) просто опрашивают один и тот же
URL агента независимо друг от друга — входящие порты на машинах с панелью не нужны.

Альтернативный push-режим (агент сам шлёт POST на панель):

```powershell
$env:PANEL_TOKEN="секретный-токен"
.\bin\station-mini2-panel.exe --addr :8080
curl.exe -X POST http://localhost:8080/api/ingest -H "Authorization: Bearer $env:PANEL_TOKEN" -H "Content-Type: application/json" --data-binary "@examples/snapshot.json"
```

## Агент для колонки

Агент — статический Go-бинарник (linux/arm64, ~2,3 МБ после UPX). В режиме pull он поднимает
read-only HTTP API на `:8081` (`GET /api/metrics`, Bearer-токен) и на каждый запрос читает `/proc`,
`/sys`, громкость и статусы сервисов. В push-режиме он раз в 2 секунды сам отправляет JSON на панель.
Секции, которых нет на устройстве, просто пропускаются.

Сборка:

```powershell
$env:CGO_ENABLED='0'; $env:GOOS='linux'; $env:GOARCH='arm64'
go build -trimpath -ldflags='-s -w' -o bin/station-mini2-agent ./cmd/agent
Remove-Item Env:CGO_ENABLED,Env:GOOS,Env:GOARCH
```

Установка на колонку (root, SSH/ADB; `scp` на колонке нет — файлы кладутся через
`adb push` или `ssh ... "cat > ..."`):

```sh
# 1. Каталог и бинарник
mkdir -p /data/opt/station-mini2-agent
adb push bin/station-mini2-agent /data/opt/station-mini2-agent/station-mini2-agent
adb shell chmod 755 /data/opt/station-mini2-agent/station-mini2-agent

# 2. Конфиг (права 600; токен не попадает в аргументы процесса)
#    pull-режим: PANEL_LISTEN=":8081" и PANEL_TOKEN (см. deploy/config.env.example)
adb push deploy/config.env.example /data/opt/station-mini2-agent/config.env
# отредактировать PANEL_LISTEN и PANEL_TOKEN на колонке
adb shell chmod 600 /data/opt/station-mini2-agent/config.env

# 3. Автозапуск
adb push deploy/S98station-agent /data/opt/station-mini2-agent/S98station-agent
adb shell mount -o remount,rw /
adb shell "cp /data/opt/station-mini2-agent/S98station-agent /etc/init.d/S98station-agent && chmod 755 /etc/init.d/S98station-agent && sync && mount -o remount,ro /"
adb shell /etc/init.d/S98station-agent start
adb shell /etc/init.d/S98station-agent status
```

Проверка без установки (один снимок и выход в push-режиме):

```sh
. /data/opt/station-mini2-agent/config.env
export PANEL_URL PANEL_TOKEN
/data/opt/station-mini2-agent/station-mini2-agent -once
```

Проверка pull-режима с другой машины:

```bash
curl -H "Authorization: Bearer $PANEL_TOKEN" http://192.168.1.60:8081/api/metrics
```

Push на несколько панелей одновременно (альтернатива pull):

```sh
PANEL_URL="http://192.168.1.10:8080/api/ingest,http://192.168.1.50:8080/api/ingest"
```

В pull-режиме панель должна иметь исходящий доступ к порту 8081 колонки (в домашней сети — да;
порт открыт только в LAN и защищён Bearer-токеном). В push-режиме агент отправляет снимок во все
адреса параллельно, а машины с панелями должны принимать входящие на выбранном порту.

Флаги агента: `-listen` (или `PANEL_LISTEN`, pull), `-server` (или `PANEL_URL`, push),
`-token` (или `PANEL_TOKEN`), `-interval 2s` (push), `-once`, `-verbose`.
Лог — `/tmp/station-mini2-agent/agent.log` (tmpfs, ротация при старте).

### Флаги сервера

| Флаг | По умолчанию | Назначение |
|---|---|---|
| `--addr` | `:8080` | адрес и порт HTTP-сервера |
| `--source` / `PANEL_SOURCE` | — | URL метрик агента для pull-режима (например, `http://192.168.1.60:8081/api/metrics`) |
| `--source-token` / `PANEL_SOURCE_TOKEN` | = `--token` | Bearer-токен для опроса агента |
| `--source-interval` | `2s` | интервал опроса агента |
| `--token` / `PANEL_TOKEN` | — | Bearer-токен для `POST /api/ingest` (и по умолчанию для `--source-token`) |
| `--demo` | `false` | синтетическая колонка и история для отладки дизайна |
| `--demo-interval` | `2s` | интервал новых demo-снимков |
| `--stale-after` | `10s` | через сколько тишины колонка считается офлайн |
| `--history` | `1800` | сколько точек истории хранить в памяти сервера |
| `--history-points` | `300` | сколько последних точек отдавать в `/api/history` |

## API

| Метод и путь | Описание |
|---|---|
| `POST /api/ingest` | принять снимок (push-режим; JSON, до 64 КБ). Нужен заголовок `Authorization: Bearer <token>`. Ответ: `204 No Content`. |
| `GET /api/state` | последний снимок, флаг `online`, `last_seen` и последняя точка `point` (без истории — ответ постоянного размера). |
| `GET /api/state/stream` | SSE-поток: событие `state` с тем же JSON при подключении и после каждого ingest; `: ping` раз в 20 с. |
| `GET /api/history?since=<ms>&limit=<n>` | точки истории: `since=0` — последние `limit` точек, `since=<t>` — только новее `t`. История хранится в памяти сервера панели. |
| `GET /api/health` | `{"status":"ok","demo":false,"version":"0.1.0"}` |

API агента на колонке (`:8081`):

| Метод и путь | Описание |
|---|---|
| `GET /api/metrics` | текущий снимок колонки (JSON, Bearer-токен). |
| `GET /healthz` | `ok` (без токена). |

Формат снимка — `examples/snapshot.json`. Все секции, кроме `device`, необязательны:
если агент чего-то не прислал, панель покажет «нет данных» вместо падения.
Агент на колонке отдаёт только текущий снимок; история хранится исключительно на сервере
панели в памяти (ring buffer, по умолчанию 1800 точек) и не пишется на колонку. Фронтенд
загружает историю один раз через `/api/history`, а дальше получает обновления по SSE
(`/api/state/stream`; при недоступности потока автоматически переходит на опрос `/api/state`
раз в 2 с) и при пропуске связи догружает пропущенное через `?since=`.

Ключевые поля:

```json
{
  "device": { "name": "Станция Мини 2", "firmware": "...", "ip": "..." },
  "uptime_s": 2613,
  "load1": 0.24,
  "memory": { "total_kb": 243996, "available_kb": 60536, "free_kb": 7024, "cached_kb": 73488 },
  "disks": [{ "mount": "/data", "total_kb": 89568, "used_kb": 66248, "avail_kb": 18712 }],
  "temperature_c": 48.0,
  "audio": { "volume": 10, "volume_max": 20, "muted": false, "player": "spotify", "state": "paused" },
  "services": [{ "name": "soloist", "label": "Soloist", "active": true, "rss_kb": 41784 }],
  "processes": [{ "name": "soloist", "rss_kb": 41784 }],
  "network": { "ssid": "Home", "rssi_dbm": -57 }
}
```

## Docker

### Готовый образ из GHCR

При публикации GitHub Release workflow `.github/workflows/release.yml` собирает и пушит образ
`ghcr.io/lixetron/station-mini2-panel` с тегами `<release-tag>` и `latest`.

```bash
cd deploy
cp panel.env.example .env   # PANEL_TOKEN и PANEL_SOURCE
docker compose up -d
```

Панель будет доступна на `http://<сервер>:8090` (порт хоста меняется в `deploy/docker-compose.yml`).
Если пакет в GHCR закрыт, на сервере нужен `docker login ghcr.io` или публичная видимость пакета.

### Локальная сборка

```bash
docker build -t station-mini2-panel .
docker run --rm -p 8080:8080 station-mini2-panel --demo
```

С токеном и pull-режимом:

```bash
docker run -d --name station-mini2-panel --restart unless-stopped \
  -p 8080:8080 -e PANEL_TOKEN=секретный-токен \
  -e PANEL_SOURCE=http://192.168.1.60:8081/api/metrics \
  station-mini2-panel
```

## Безопасность

- Панель не имеет собственной авторизации пользователей — рассчитана на доверенную
  локальную сеть или VPN. Не выставляйте её в интернет напрямую; при необходимости
  ставьте за reverse proxy с авторизацией (Traefik, nginx basic auth, Authelia и т.п.).
- API агента (`:8081`) и `POST /api/ingest` защищены Bearer-токеном; токен хранится в
  `config.env` с правами `600` и не передаётся аргументом командной строки.
- В репозитории нет секретов и личных данных; примеры используют условные IP и MAC.

## Структура

```text
cmd/server/          HTTP-сервер, флаги, demo-генератор истории
cmd/agent/           агент для колонки (сборка linux/arm64)
internal/telemetry/  формат снимка и валидация
internal/store/      последний снимок + кольцевая история
internal/demo/       синтетическая колонка для отладки
internal/server/     API и раздача встроенного фронтенда
internal/agent/      сбор метрик из /proc, /sys и файлов состояния; HTTP API и push
internal/poller/     опрос GET /api/metrics агента (pull-режим)
deploy/              init-скрипт S98station-agent, config.env, docker-compose.yml
web/                 React + Vite + TypeScript + Tailwind
examples/snapshot.json
```

## Разработка

```bash
go test ./...
cd web && npm run build
```

## Дорожная карта

- [x] Агент для колонки: статический Go-бинарник (arm64), чтение `/proc`, `/sys`,
  громкости и статусов сервисов; pull-режим (`GET /api/metrics`) и push-режим (`POST`).
- [ ] Управление громкостью и сервисами с панели (отдельный шаг, через `glagol`/агент).
- [ ] Интеграция с Home Assistant (MQTT/HTTP).

## Лицензия

MIT. Проект не связан с Яндексом; «Яндекс Станция» — товарный знак его владельца.
