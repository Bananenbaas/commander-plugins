# Commander plugins

Plugins for [Commander](https://github.com/Bananenbaas/commander), the
open-source program for gaming devices. A plugin is a separate program that
Commander starts; it gives values, signals and actions that you place on
your own devices. See Commander's `docs/PLUGINS.md` for the protocol.

## Plugins

| Plugin | What it does | Repo |
|---|---|---|
| Star Citizen | Live game state and game actions from Star Citizen's telemetry service | [commander-plugin-star-citizen](https://github.com/Bananenbaas/commander-plugin-star-citizen) |

## Installing a plugin

Put the plugin's folder in `plugins\` of Commander's configuration folder,
then switch it on in Commander's Settings.

## Shared code

`protocol/` (coming) is a Go package for Commander's plugin protocol, for
plugins written in Go.

## Licence

MIT, see [LICENSE](LICENSE).
