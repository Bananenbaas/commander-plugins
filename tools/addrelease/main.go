package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"
)

const longestRun = 10 * time.Minute

func main() {
	id := flag.String("id", "", "the `id` of the plugin in plugins.json")
	tag := flag.String("tag", "", "the `tag` of the release, such as v1.1.0")
	file := flag.String("list", "plugins.json", "the `file` with the plugins")
	text := flag.String("text", "pull-request.md", "the `file` for the text of the pull request")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), longestRun)
	defer cancel()
	if err := add(ctx, newSource(http.DefaultTransport, os.Getenv("GH_TOKEN")), *file, *text, *id, *tag); err != nil {
		fmt.Fprintf(os.Stderr, "addrelease: %v\n", err)
		os.Exit(1)
	}
}
