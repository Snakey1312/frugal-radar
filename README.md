# FrugalRadar

Local-first Romanian + EU price radar built with **Go + Wails v2 (WebView2)**.

Discovers offers via Serper (`/shopping` + `/search`), filters out brand/model noise, splits distinct sub-models, enriches reachable unpriced Romanian product pages via JSON-LD, and ranks offers by true landed cost (delivery channel + COD rules + memberships).

## Requirements
- Windows (WebView2 runtime built into Windows 10/11)
- [Go 1.24+](https://go.dev/dl/)
- [Wails v2 CLI](https://wails.io/docs/gettingstarted/installation) (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`)
- A free [Serper.dev](https://serper.dev) API key (entered in **Preferences** inside the app, stored locally in `%APPDATA%\FrugalRadar\prefs.json`, or via `SERPER_API_KEY` for CLI runs)

## Run & Build

```powershell
# Run unit tests
go test ./...

# Run CLI search (RO + optional EU reference)
$env:SERPER_API_KEY="your-key"
go run ./cmd/cli "Nike Air Max Plus Black"
go run ./cmd/cli --eu "GymBeam Veinz"

# Build standalone desktop executable -> build/bin/frugal-radar.exe
wails build
```
