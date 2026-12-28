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

## Updates through Commander

Commander offers updates only for the plugins in the list above, and only for
versions that we approved. You find them on the **Updates** page. Older versions
of Commander don't show plugins on that page.

- **New plugins:** we look at a plugin before we add it to the list.
- **New versions:** we approve every version separately. Commander installs
  only the exact ZIP file that we approved. It checks this with the file's
  checksum in `plugins.json`.
- **Plugins that aren't in the list:** they work in Commander, but don't get
  updates through it.
- **Plugins that we remove from the list:** they get no more updates through
  Commander.

### Approve a version

For maintainers: publish the release in the plugin's own repo first. It needs
three files:

- The ZIP file, with one folder that has the plugin's id as its name.
- `plugin-release.json`, with `id`, `version` (the tag), `min_commander` (the
  oldest version of Commander that works) and `zip` (the name of the ZIP file).
  The same file is in the ZIP file, next to `plugin.toml`: Commander reads there
  which version is installed.
- `SHA256SUMS.txt`, with the checksums of the other two.

Then add it to the list:

1. On the **Actions** tab, open **Add a release** and select **Run workflow**.
2. Enter the plugin's id and the tag of the release, and start the workflow. It
   checks the release and makes a pull request.
3. Check that `github-actions` made the pull request and that it only adds the
   release you expect to `plugins.json`. Go by the changed lines, not by the
   description: anyone can open a pull request that looks the same.
4. Download the ZIP file and look at what is in it. Its SHA-256, which
   `Get-FileHash` shows in PowerShell, has to be the `sha256` in the changed
   lines. If it isn't, don't merge: the file was replaced.
5. On the branch of the pull request, fill in `changes` in `plugins.json`: 1 to
   12 lines of plain English for users.
6. Merge the pull request when its tests pass. That approves the version.

If you close the pull request without merging it, delete its branch before you
start the workflow for the same version again.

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
