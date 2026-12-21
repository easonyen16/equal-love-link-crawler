# equal-love-link-crawler

A CLI tool to back up chat messages and media from the [=LOVE](https://equal-love.link.cosm.jp/), [≠ME](https://not-equal-me.link.cosm.jp/) and [≒JOY](https://nearly-equal-joy.link.cosm.jp/) fan platforms.

## Features

- Supports =LOVE, ≠ME and ≒JOY platforms
- Backups are organized into per-group folders (`equal-love` / `not-equal-me` / `nearly-equal-joy`)
- Login with your account
- List all talk rooms with subscription status
- Back up chat messages and media (images, videos and voice) from subscribed rooms
- Incremental backup — stops when it encounters already-saved content
- Files are named and timestamped using Japan Standard Time (JST)

## Requirements

- Go 1.26

## Usage

```bash
go run ./cmd/backup
```

You will be prompted to select a group, then enter your email and password. The password input is hidden.

```
グループ選択:
  1) =LOVE
  2) ≠ME
  3) ≒JOY
グループを選んでください (1/2/3): 1
Email: your@email.com
Password:

=== 購読済み (2/10) ===
  佐々木 舞香    Maika Sasaki
  齋藤 樹愛羅    Kiara Saito

=== 未購読 (8/10) ===
  ...

佐々木 舞香 のバックアップ開始...
  佐々木 舞香: 30 件保存 (page 1)
  佐々木 舞香: 30 件保存 (page 2)
```

If the official terms of use or privacy policy have been updated and your account has not accepted them yet, the API refuses to list talk rooms. The tool then asks `Accept the current terms on this account? [y/N]`: answer `y` to accept the current versions (the same as tapping "agree" in the official app) and continue, or accept them in the app and run again.

## Output Structure

```
download/
└── equal-love/                       # per-group folder
    ├── 佐々木 舞香/
    │   ├── 20260101120000.txt        # text message
    │   ├── 20260101120000.jpeg       # single media attachment
    │   ├── 20260102093000.txt
    │   ├── 20260102093000-1.jpeg     # multiple media attachments
    │   └── 20260102093000-2.jpeg
    └── 齋藤 樹愛羅/
        └── ...
```

- File names are formatted as `YYYYMMDDHHmmss` in JST
- File modification times are set to match the original message timestamp
- Only artist-posted messages are saved (user replies are skipped)
- Media types supported: `jpeg`, `png`, `mp4`

## Project Structure

```
.
├── api/message/       # API client (auth, talk rooms, chat)
├── internal/backup/   # Backup logic (download, save, pagination)
└── cmd/backup/        # CLI entry point
```

## Build

```bash
go build -o backup ./cmd/backup
./backup
```

## API

Since the December 2026 update, all three apps use one API at `api.link.cosm.jp` (Connect with `application/proto`); the platforms differ only by tenant ID. The old `api.entertainment-platform-auth.cosm.jp` and `v3.api.*.link.cosm.jp` endpoints no longer work. There is no published `.proto`: the field numbers were worked out from the app's traffic and are noted in the comments in `api/message/`. `api/message/wire.go` is a minimal protobuf encoder/decoder, so the tool has no protobuf dependency.
