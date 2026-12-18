# Wichtelbot the Sequel

Christmas is nice and all. But finding gifts for everybody sucks, especial if your family is getting bigger each year.
That's why I came up with a solution. Battle tested on my own family 3 years in a row and now usable for everybody.

![](docs/wichtelbot.jpeg)


## [Play live on www.wichtelbot.com](https://www.wichtelbot.com/)

## How to play
Wichtelbot is App used to randomly assign Partners. Like Secret Santa.
The moderator registers a new party and then sends out invitations. When everybody is registered, the moderator presses the play button.
Each user will now see the assigned person. The party will persist for 3 Days. Then together with its users it will be deleted.

## Features
- <b>Notice</b>: Each player can leave a notice. Mainly used for allergies and picky family members.
- <b>Blacklist</b>: Additionally, each player can blacklist another. This feature has to be enabled by the moderator. This is very handy for parties with many couples, who want to exclude each other to make it more fun.
- <b>English & German</b>: Multi language support. Renders German if your browser is German.

## Technologies
Frontend with HTMX and Tailwind. Backend in go using only the standard libraries. The only exception is the sqlite3 driver.

## Privacy
There are no emails, no tracking and no ads. Members simply register with any imaginary name and a password. 3 Days later it gets deleted.
This also means there is no safe net. Forget your password and your user is gone.

## Local test environment
`scripts/testenv.sh` runs the dev server on http://localhost:3000 from `.testenv/` with its own throwaway database
(the real `db/` is not touched) and seeds a fake party. Needs `go` and `curl`.

```sh
scripts/testenv.sh start    # build current checkout, start, print party link and fake users
scripts/testenv.sh stop
scripts/testenv.sh restart  # rebuild after Go changes, keeps the database
scripts/testenv.sh reset    # wipe the database and start over with a fresh party
scripts/testenv.sh status   # party link and users again
scripts/testenv.sh seed     # add another party
scripts/testenv.sh logs
```

All fake users have the password `test`. Templates are symlinked, so template changes only need a browser reload.

## Deploy
All settings live in `.env`, see `.env.dist`.

### Binary + systemd
```sh
scripts/build.sh               # test + build a static binary to dist/wichtelbot (needs gcc, cgo)
scripts/package.sh             # dist/wichtelbot-<version>-linux-amd64.tar.gz incl. systemd unit + installer
scripts/deploy.sh user@server  # package, upload and install via ssh (asks for sudo on the server)
```

Or install a package by hand on the server:
```sh
tar xzf wichtelbot-*.tar.gz && cd wichtelbot-*/ && sudo ./install.sh
```

`install.sh` installs to `/opt/wichtelbot` and runs the service as the system user `wichtelbot`
(`deploy/wichtelbot.service`). Upgrades keep `.env` and the database and back it up to `db/wichtel.db.bak`.
On the first install edit `/opt/wichtelbot/.env`, then `sudo systemctl start wichtelbot`.
Logs: `journalctl -u wichtelbot -f`.

### Admin
`wichtelbot admin` is a small maintenance CLI. It never shows passwords, notices or who drew whom.
```
status                       settings, database and party overview
stats [days]                 games played and users registered per day
party:list                   all parties with state, size and expiry
party:show <key>             members of a party (names and roles only)
party:delete <key> --yes     delete a party and all its users
user:password <key> <name>   set a member's password (asks, or reads stdin), logs them out
user:logout <key> <name>     end all sessions of a member
session:list [key]           members with active sessions
session:clear --yes          end all sessions
cleanup [--dry-run]          delete expired parties and sessions now
db:backup [file]             consistent copy of the database, safe while running
```

Call it as `wichtelctl <command>` on a systemd install (runs as the service user),
`scripts/docker.sh admin <command>` for the container, or `./wichtelbot admin <command>` in the app directory.

### Docker / Podman
```sh
scripts/docker.sh build     # build the image from the current checkout
scripts/docker.sh start     # init db + run detached, restarts unless stopped
scripts/docker.sh restart   # after a new build
scripts/docker.sh stop
scripts/docker.sh logs
scripts/docker.sh save      # export the image to dist/ ...
scripts/docker.sh load FILE # ... and import it on a server without the repo
```

`.env` and `db/` are taken from `DATA_DIR` (default: repo root); `.env` is created from `.env.dist` if missing.
`PUBLISH_ADDR=127.0.0.1` publishes only on localhost, for a proxy on the same host.
`CONTAINER_ENGINE` picks `docker` or `podman` (default: whichever is installed).

Without the script:
```sh
docker build -t wichtelbot .
docker run --rm -v $PWD/.env:/usr/src/wichtelbot/.env:ro -v $PWD/db:/usr/src/wichtelbot/db wichtelbot init
docker run -d --name wichtelbot --restart unless-stopped -p 8000:8000 \
  -v $PWD/.env:/usr/src/wichtelbot/.env:ro -v $PWD/db:/usr/src/wichtelbot/db wichtelbot prod
```
