# Running Sentinel on your own computer

This guide assumes you have never seen the project. Follow **Path A (Docker)**. Path B is a fallback for when Docker will not run.

Sentinel is a web application firewall (WAF). It sits in front of a website, checks every request, blocks attacks and shows each decision on a dashboard.

```
your browser --> gateway :8080 --> practice shop (deliberately vulnerable)
                    |
                    +--> database --> dashboard :5173
```

> **Warning.** The practice shop (`demo-site/`) has real security holes on purpose. Run it only on your own computer. Never put it on a server or make it reachable by other people.

You need the whole project folder. Check that it contains `docker-compose.yml` and that `dashboard/` holds a `package.json`. If `dashboard/` holds only a `README.md`, you have an old version.

All commands are typed in a terminal, **inside the project folder**:

- **Windows:** open the folder in File Explorer, right-click, "Open in Terminal" (PowerShell).
- **macOS:** open Terminal, type `cd ` (with a space), drag the folder onto the window, press Enter.

---

## Path A: Docker (recommended)

### A1. Install the prerequisites

**Windows 10/11**
1. Open PowerShell **as Administrator**, run `wsl --install`, then restart the computer.
2. Install [Docker Desktop](https://www.docker.com/products/docker-desktop/) and keep "Use WSL 2" ticked.
3. Start Docker Desktop and wait until it says it is running.
4. Install [Git for Windows](https://git-scm.com/download/win). It provides **Git Bash**, needed for the `.sh` scripts.

**macOS**
1. Install [Docker Desktop](https://www.docker.com/products/docker-desktop/) (pick Apple silicon or Intel).
2. Start it and wait until it says it is running.

**Linux:** install Docker Engine and the Compose plugin.

Check it works: `docker compose version` should print a version number.

### A2. Create your settings file

Windows:
```powershell
Copy-Item .env.example .env
notepad .env
```
macOS / Linux:
```bash
cp .env.example .env
open -e .env        # or any text editor
```

Change these two lines. Leave the rest.

| Setting | What it is | Rules |
|---|---|---|
| `POSTGRES_PASSWORD` | database password | letters, digits, `-` and `_` only |
| `ADMIN_TOKEN` | secret key for the admin API | at least 24 characters |

Generate a random value (run it twice, once for each setting).

Windows PowerShell:
```powershell
$b = New-Object byte[] 32; [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b); -join ($b | ForEach-Object { $_.ToString('x2') })
```
macOS / Linux:
```bash
openssl rand -hex 32
```

Write the value straight after `=`, with no quotes and no spaces. Do not share or commit `.env`.

### A3. Start

```bash
docker compose up --build
```

The first run downloads and builds for a few minutes. Leave the window open: it shows the logs. When you see `gateway started` and `database migrations up to date`, it is ready. Then go to [What you should see](#what-you-should-see).

---

## Path B: without Docker

You run four programs, each in its own terminal window.

### B1. Install

| Tool | Version | Windows | macOS (with [Homebrew](https://brew.sh)) |
|---|---|---|---|
| Node.js | 22.22.2 or newer | `winget install OpenJS.NodeJS.LTS` | `brew install node` |
| Go | 1.24 or newer | `winget install GoLang.Go` | `brew install go` |
| PostgreSQL | 16 | [installer](https://www.postgresql.org/download/windows/) (note the password you give the `postgres` user) | `brew install postgresql@16` then `brew services start postgresql@16` |

Open a **new** terminal after installing, then check `node --version` and `go version`.

### B2. Create the database (once)

Choose a password (letters, digits, `-`, `_`) and use it in place of `CHANGE_ME`.

Windows (asks for the `postgres` password you chose in the installer, twice):
```powershell
& "C:\Program Files\PostgreSQL\16\bin\psql.exe" -U postgres -h 127.0.0.1 -c "CREATE USER sentinel WITH PASSWORD 'CHANGE_ME';"
& "C:\Program Files\PostgreSQL\16\bin\psql.exe" -U postgres -h 127.0.0.1 -c "CREATE DATABASE sentinel OWNER sentinel;"
```
macOS:
```bash
"$(brew --prefix postgresql@16)/bin/psql" -d postgres -c "CREATE USER sentinel WITH PASSWORD 'CHANGE_ME';"
"$(brew --prefix postgresql@16)/bin/psql" -d postgres -c "CREATE DATABASE sentinel OWNER sentinel;"
```

The tables are created automatically by the gateway.

### B3. Terminal 1: practice shop

```bash
cd demo-site
npm ci
npm start
```
It listens on `127.0.0.1:3000` only.

### B4. Terminal 2: gateway

Use your database password, and make up an `ADMIN_TOKEN` of 24 characters or more ([how](#a2-create-your-settings-file)). The gateway does **not** read `.env`; these variables last as long as the terminal window.

Windows PowerShell:
```powershell
cd gateway
$env:DATABASE_URL = "postgres://sentinel:CHANGE_ME@127.0.0.1:5432/sentinel?sslmode=disable"
$env:ADMIN_TOKEN = "put-your-long-random-token-here"
$env:UPSTREAM_URL = "http://127.0.0.1:3000"
$env:PROXY_ADDR = "127.0.0.1:8080"
$env:WAF_MODE = "block"
go run ./cmd/gateway
```
macOS / Linux:
```bash
cd gateway
export DATABASE_URL="postgres://sentinel:CHANGE_ME@127.0.0.1:5432/sentinel?sslmode=disable"
export ADMIN_TOKEN="put-your-long-random-token-here"
export UPSTREAM_URL="http://127.0.0.1:3000"
export PROXY_ADDR="127.0.0.1:8080"
export WAF_MODE="block"
go run ./cmd/gateway
```

Keep `PROXY_ADDR` as shown. Without it the gateway, and the vulnerable shop behind it, would be reachable from your network.

### B5. Terminal 3: dashboard

Windows PowerShell:
```powershell
cd dashboard
Copy-Item .env.example .env
notepad .env      # set ADMIN_TOKEN to the SAME value as in terminal 2
npm ci
npm run dev
```
macOS / Linux:
```bash
cd dashboard
cp .env.example .env
nano .env         # set ADMIN_TOKEN to the SAME value as in terminal 2
npm ci
npm run dev
```

---

## What you should see

| Address | What you should see |
|---|---|
| http://localhost:8080 | The shop "Corner Supply Co." with a red banner and a link to the dashboard. Everything here goes through the firewall. |
| http://localhost:8080/login | A sign-in form. `alice` / `pw123` shows "Welcome alice". |
| http://localhost:8080/search | A search box that repeats what you typed. |
| http://localhost:8080/file?name=welcome.txt | One line of plain text: "Welcome. This is a harmless public sample file." |
| http://localhost:5173 | **Overview**: totals, block rate and charts. A green **Healthy** badge at the top right. |
| http://localhost:5173/live | **Live traffic**: a green "Live" dot, then one row per request as it happens. |
| http://localhost:5173/events | **Events**: searchable history. Click a request's path for the details. |
| http://localhost:5173/rules | **Rules**: the active detection rules (read-only). |
| http://127.0.0.1:9090/api/health | `"unauthorized"`. This is correct: the admin API needs the token, which your browser does not have. |

In Path A the shop has no address of its own: port 3000 is not reachable, so every visit must pass the firewall.

To check everything at once, in **Git Bash** (Windows) or Terminal (macOS), with the stack running:
```bash
bash scripts/smoke-test.sh
```
Expect five `PASS` lines and `SMOKE TEST OK`.

---

## A 5-minute demo

Put two browser windows side by side: the shop (http://localhost:8080) and the dashboard's **Live** page (http://localhost:5173/live).

**1. Normal visitors get through (1 min).** On the shop, search for `notebook`, then sign in with `alice` / `pw123`. Live shows green **Allowed** rows. Loading a page also loads `/style.css`, so you see two rows per page.

**2. Attacks are stopped (2 min).**

| Where | Type this | Attack |
|---|---|---|
| Search box | `<script>alert(1)</script>` | cross-site scripting (XSS) |
| Sign in, username (any password) | `admin' --` | SQL injection login bypass |
| Home page, "File name" box | `../secret/flag.txt` | path traversal |

Each time the browser shows only `{"blocked":true,"request_id":"..."}`, and Live shows a red **Blocked** row with a category and a score (5 or more is blocked). The reply never says which rule fired, so an attacker learns nothing.

You may see a second blocked row for `/favicon.ico`. The browser asks for the tab icon and sends the attack address along as the "Referer", which the firewall also checks.

**3. Investigate (1 min).** Open **Events**, set *Action* to Blocked, press **Apply**, and click a request's path. Copy the request ID from a blocked page into *Search* to find that exact request. Passwords and form bodies are never stored.

For fuller charts on **Overview**, run `bash scripts/generate-traffic.sh 5`.

**4. What would happen without the firewall (1 min).** Switch to `detect` mode: it records attacks but lets them through.

- Path A: in `.env` set `WAF_MODE=detect`, then in a **second** terminal run `docker compose up -d`.
- Path B: in terminal 2 press Ctrl+C, set `WAF_MODE` to `detect`, run `go run ./cmd/gateway` again.

Repeat the three attacks. Now the script pops an alert box, `admin' --` shows **Welcome admin** without the password, and the file box reveals the secret flag. On the dashboard they appear as **Would block** (Overview has a tile for it).

**Set `WAF_MODE=block` again** the same way, and repeat one attack to show it is blocked.

---

## Stop and reset

| | Path A (Docker) | Path B (native) |
|---|---|---|
| Stop | Ctrl+C, or `docker compose down` | Ctrl+C in each terminal |
| Start again | `docker compose up` | repeat B3 to B5 |
| Delete all recorded events | `docker compose down -v` (removes the Postgres volume) | `DROP DATABASE sentinel;` then create it again (B2) |

`docker compose down` keeps your history. Adding `-v` erases it, and there is no undo.

---

## Troubleshooting

| Problem | Cause and fix |
|---|---|
| `port is already allocated` / `address already in use` | Another program holds 8080, 9090 or 5173 (Path B also 3000, 5432). Find it: Windows `netstat -ano \| findstr :8080`, macOS `lsof -nP -iTCP:8080 -sTCP:LISTEN`. Close it, or an old copy of this project with `docker compose down`. |
| Dashboard badge says **API down** | The gateway is not running or cannot be reached. Path A: `docker compose ps`, then `docker compose logs gateway`. Path B: look at terminal 2. |
| Dashboard badge says **Health unknown**, pages show an error | Usually an `ADMIN_TOKEN` mismatch. Path A: run `docker compose up -d` after editing `.env`. Path B: make `dashboard/.env` match terminal 2, then restart `npm run dev`. |
| Badge says **Degraded**, or the log says `password authentication failed` | The gateway cannot use the database (it still blocks attacks). Either the database is not running, or `POSTGRES_PASSWORD` was changed after the first start: the old one is stored with the data. Put the old one back, or erase with `docker compose down -v`. |
| Gateway fails to start or cannot connect after you chose a password with `@ : / # ? %` | The password is placed inside a web address. Use only letters, digits, `-` and `_`, then `docker compose down -v` and start again (erases history). |
| `429 Too Many Requests` / `toomanyrequests` while building | Docker Hub limits anonymous downloads. Create a free account, run `docker login`, try again (or wait a few hours). |
| `Cannot connect to the Docker daemon` | Docker Desktop is not running. Start it and wait. |
| `set ADMIN_TOKEN in .env` | You have no `.env`, or the line is empty. See A2. |
| Scripts fail with `$'\r': command not found` | A file has Windows line endings. Run `sed -i 's/\r$//' scripts/*.sh` in Git Bash. |
| PowerShell cannot run a `.sh` script | The scripts need bash. Use **Git Bash** (or WSL): `bash scripts/smoke-test.sh`. |
| PowerShell: `npm.ps1 cannot be loaded because running scripts is disabled` | Type `npm.cmd` instead of `npm`. |
| Smoke test: attack got 200 instead of 403 | `WAF_MODE` is `detect`. Set it back to `block` (demo step 4). |
| An ordinary sentence is blocked | Known limitation: text that looks like SQL can be blocked. See "Known limitations" in the [README](../README.md). |
