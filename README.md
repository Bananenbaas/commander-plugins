# Commander plugins

Plugins for [Commander](https://github.com/Bananenbaas/commander), the
open-source program for gaming devices. A plugin is a separate program that
Commander starts; it gives values, signals and actions that you place on
your own devices. See Commander's `docs/PLUGINS.md` for the protocol.

## Plugins

| Plugin | What it does | Repo |
|---|---|---|
| SC Link for Star Citizen (unofficial) | Live game state and game actions from Star Citizen's telemetry service. In development: there is no download yet. | [commander-plugin-star-citizen](https://github.com/Bananenbaas/commander-plugin-star-citizen) |

The same list, for programs to read, is in [`plugins.json`](plugins.json);
`id` is the name of the plugin's folder in Commander.

## Installing a plugin

Put the plugin's folder in `plugins\` of Commander's configuration folder,
then switch it on in Commander's Settings.

## Shared code

`protocol/` is a Go package for Commander's plugin protocol, for
plugins written in Go.

Add it to your plugin's module:

```
go get github.com/Bananenbaas/commander-plugins@v0.2.1
```

```go
package main

import (
	"errors"
	"os"
	"time"

	"github.com/Bananenbaas/commander-plugins/protocol"
)

func main() {
	conn := protocol.New(os.Stdin, os.Stdout)
	err := conn.SendHello(protocol.Hello{
		Values: []protocol.Entry{{ID: "started", Name: "Start time"}},
	})
	if err != nil {
		return
	}
	started := time.Now().Format("15:04")
	err = conn.Send([]protocol.Value{{ID: "started", Text: started}}, nil)
	if err != nil {
		return
	}
	for {
		message, err := conn.Next()
		if errors.Is(err, protocol.ErrBadLine) {
			continue
		}
		if err != nil {
			return
		}
		if message.Pressed != nil {
			if _, err := conn.Log("pressed at " + message.Pressed.Button); err != nil {
				return
			}
		}
	}
}
```

This plugin shows when it was started, and logs each press of a button that
shows it. It ends when Commander closes its input.

Versions are tags of this repo, such as `v0.2.1`. A published version never
changes: a correction gets a new number. Before `v1.0.0` a new minor version
(`v0.3.0`) may change the package in a way that needs changes in your plugin;
a patch version (`v0.2.2`) does not. The version of Commander's protocol is a
separate number, `protocol.Version`.

How the package behaves is in [`protocol/README.md`](protocol/README.md).

## License

MIT, see [LICENSE](LICENSE).
