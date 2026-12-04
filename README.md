# Blue Commander

Dual-pane, blue-themed TUI file manager written in Go. Runs on Windows, WSL/Linux and Termux.

## Build
```
go mod tidy
go build -o bluecmd .
```
Cross-compile: `GOOS=windows GOARCH=amd64 go build -o bluecmd.exe .`

## Releases
Every push to `main` builds Windows, Linux (WSL) and Termux (arm64/arm) binaries via GitHub Actions
and publishes them as a GitHub Release. Progress and the release URL are sent to ntfy.sh/az_alerts.

## Keys
Press `?` inside the app. Highlights: `Tab` switch pane, `Space` select, `c` copy, `m` move, `d` delete,
`r` rename, `e` set extension, `b` regex rename, `/` filter, `f` recursive find, `t` new tab.
