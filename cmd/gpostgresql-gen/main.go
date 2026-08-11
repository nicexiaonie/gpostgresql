package main

import (
	"context"
	"os"

	"github.com/nicexiaonie/gpostgresql/cli"
)

func main() {
	app := cli.App{
		Runner: cli.GeneratorRunner{},
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	}
	os.Exit(app.Run(context.Background(), os.Args[1:]))
}
