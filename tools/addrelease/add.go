package main

import (
	"context"
	"fmt"
	"os"
	"slices"

	"github.com/Bananenbaas/commander-plugins/internal/list"
)

func add(ctx context.Context, from source, listFile, textFile, id, tag string) error {
	content, err := os.ReadFile(listFile)
	if err != nil {
		return err
	}
	plugins, err := list.Parse(content)
	if err != nil {
		return fmt.Errorf("%s: %w", listFile, err)
	}
	at := slices.IndexFunc(plugins, func(p list.Plugin) bool { return p.ID == id })
	if at < 0 {
		return fmt.Errorf("%s has no plugin with the id %q", listFile, id)
	}
	plugin := &plugins[at]
	release, err := from.release(ctx, plugin.ID, plugin.Repo, tag)
	if err != nil {
		return err
	}
	if plugin.Releases, err = list.Add(plugin.Releases, release); err != nil {
		return err
	}
	content, err = list.Format(plugins)
	if err != nil {
		return err
	}
	if err := os.WriteFile(textFile, []byte(textFor(*plugin, release)), 0o644); err != nil {
		return err
	}
	return os.WriteFile(listFile, content, 0o644)
}

func textFor(p list.Plugin, r list.Release) string {
	return fmt.Sprintf(`This adds [%[2]s of %[1]s](%[3]s/releases/tag/%[2]s) to `+"`plugins.json`"+`.

| | |
|---|---|
| File | `+"`%[4]s`"+` |
| Size | %[5]d bytes |
| SHA-256 | `+"`%[6]s`"+` |
| Works with | Commander %[7]s or newer |

The ZIP file matches its checksum in the release's `+"`SHA256SUMS.txt`"+`. The
workflow didn't look inside it.

Before you merge:

1. Check that this is the release you expect.
2. Download the ZIP file and look at what is in it. Its SHA-256, which
   `+"`Get-FileHash`"+` shows in PowerShell, has to be the `+"`sha256`"+` in the changed
   lines of `+"`plugins.json`"+`. If it isn't, don't merge.
3. In `+"`plugins.json`"+`, on the branch of this pull request, fill in `+"`changes`"+`:
   1 to 12 lines of plain English, each up to 240 characters.
4. Wait for the tests. They start when you commit your lines, and fail as long
   as `+"`changes`"+` is empty.

Merging approves this version: Commander can then offer it as an update.
`, p.ID, r.Version, p.Repo, r.Zip, r.Size, r.SHA256, r.MinCommander)
}
