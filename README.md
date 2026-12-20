# station-mini2-panel

Лёгкая веб-панель состояния для Яндекс Станции Мини 2 (и похожих колонок на Quasar):
память, флеш-память, температура, громкость, плееры, сервисы и крупнейшие процессы.
Колонка остаётся лёгкой — маленький агент отправляет JSON по `POST /api/ingest`, а сервер
хранит последний снимок и короткую историю для графиков.

![Панель состояния Станции Мини 2](docs/screenshot.png)

## Что показывает

- **Память** — доступно/занято, кэш, буферы и график доступной памяти за 10 минут.
- **Температура** — `soc_thermal` на 7-сегментном LED-табло, шкала «норма / тепло / горячо», график.
- **Хранилище** — `/data` и `/tmp`: свободное место, занятость, предупреждение, когда флеш почти заполнен.
- **Звук** — уровень громкости 0–20 (как шаги колонки), mute, активный источник и громкость Soloist.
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

```bash
PANEL_TOKEN=секретный-токен go run ./cmd/server --addr :8080
```

Или соберите бинарник:

```bash
go build -o bin/station-mini2-panel ./cmd/server
PANEL_TOKEN=секретный-токен ./bin/station-mini2-panel --addr :8080
```

Проверьте приём данных тестовым снимком:

```bash
curl -X POST http://localhost:8080/api/ingest \
  -H "Authorization: Bearer $PANEL_TOKEN" \
  -H "Content-Type: application/json" \
  --data-binary @examples/snapshot.json
```

## Агент для колонки

Агент — статический Go-бинарник (linux/arm64, ~2,3 МБ после UPX), который раз в 2 секунды
читает `/proc`, `/sys`, громкость и статусы сервисов и отправляет JSON на панель.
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
adb push deploy/config.env.example /data/opt/station-mini2-agent/config.env
# отредактировать PANEL_URL и PANEL_TOKEN на колонке
adb shell chmod 600 /data/opt/station-mini2-agent/config.env

# 3. Автозапуск
adb push deploy/S98station-agent /data/opt/station-mini2-agent/S98station-agent
adb shell mount -o remount,rw /
adb shell "cp /data/opt/station-mini2-agent/S98station-agent /etc/init.d/S98station-agent && chmod 755 /etc/init.d/S98station-agent && sync && mount -o remount,ro /"
adb shell /etc/init.d/S98station-agent start
adb shell /etc/init.d/S98station-agent status
```

Проверка без установки (один снимок и выход):

```sh
. /data/opt/station-mini2-agent/config.env
export PANEL_URL PANEL_TOKEN
/data/opt/station-mini2-agent/station-mini2-agent -once
```

Несколько панелей одновременно (например, домашний сервер и локальная машина для отладки):

```sh
PANEL_URL="http://192.168.20.1:8080/api/ingest,http://192.168.20.50:8080/api/ingest"
```

Агент отправляет снимок во все адреса параллельно; каждая панель хранит свою историю.
Локальный сервер на Windows должен принимать входящие на выбранном порту (правило
брандмауэра для IP колонки). Для отладки интерфейса без второго экземпляра панели удобнее
запустить `npm run dev` и направить прокси `/api` на домашний сервер.

Флаги агента: `-server` (или `PANEL_URL`), `-token` (или `PANEL_TOKEN`), `-interval 2s`,
`-once`, `-verbose`. Лог — `/tmp/station-mini2-agent/agent.log` (tmpfs, ротация при старте).

### Флаги сервера

| Флаг | По умолчанию | Назначение |
|---|---|---|
| `--addr` | `:8080` | адрес и порт HTTP-сервера |
| `--token` / `PANEL_TOKEN` | — | Bearer-токен для `POST /api/ingest` (обязателен вне `--demo`) |
| `--demo` | `false` | синтетическая колонка и история для отладки дизайна |
| `--demo-interval` | `2s` | интервал новых demo-снимков |
| `--stale-after` | `10s` | через сколько тишины колонка считается офлайн |
| `--history` | `1800` | сколько точек истории хранить в памяти |
| `--state-points` | `300` | сколько последних точек отдавать в `/api/state` |

## API

| Метод и путь | Описание |
|---|---|
| `POST /api/ingest` | принять снимок (JSON, до 64 КБ). Нужен заголовок `Authorization: Bearer <token>`. Ответ: `204 No Content`. |
| `GET /api/state` | последний снимок, флаг `online`, `last_seen` и история для графиков. |
| `GET /api/health` | `{"status":"ok","demo":false,"version":"0.1.0"}` |

Формат снимка — `examples/snapshot.json`. Все секции, кроме `device`, необязательны:
если агент чего-то не прислал, панель покажет «нет данных» вместо падения.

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

```bash
docker build -t station-mini2-panel .
docker run --rm -p 8080:8080 station-mini2-panel --demo
```

С токеном:

```bash
docker run -d --name station-mini2-panel --restart unless-stopped \
  -p 8080:8080 -e PANEL_TOKEN=секретный-токен station-mini2-panel
```

## Безопасность

- Панель не имеет собственной авторизации пользователей — рассчитана на доверенную
  локальную сеть или VPN. Не выставляйте её в интернет напрямую; при необходимости
  ставьте за reverse proxy с авторизацией (Traefik, nginx basic auth, Authelia и т.п.).
- `POST /api/ingest` защищён Bearer-токеном; без `PANEL_TOKEN` сервер не запустится вне
  `--demo`.
- В репозитории нет секретов и личных данных; примеры используют условные IP и MAC.

## Структура

```text
cmd/server/          HTTP-сервер, флаги, demo-генератор истории
cmd/agent/           агент для колонки (сборка linux/arm64)
internal/telemetry/  формат снимка и валидация
internal/store/      последний снимок + кольцевая история
internal/demo/       синтетическая колонка для отладки
internal/server/     API и раздача встроенного фронтенда
internal/agent/      сбор метрик из /proc, /sys и файлов состояния; отправка POST
deploy/              init-скрипт S98station-agent и пример config.env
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
  громкости и статусов сервисов; отправка раз в 2 секунды (в т.ч. на несколько панелей).
- [ ] Управление громкостью и сервисами с панели (отдельный шаг, через `glagol`/агент).
- [ ] Интеграция с Home Assistant (MQTT/HTTP).

## Лицензия

MIT. Проект не связан с Яндексом; «Яндекс Станция» — товарный знак его владельца.
