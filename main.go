// JI-Collections is a Prusa Connect Local module.
package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"github.com/prusa3d/prusa-connect/sdk/deviceapi"
	"github.com/prusa3d/prusa-connect/sdk/storageapi"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/prusa3d/prusa-connect/sdk/extension"
	"github.com/prusa3d/prusa-connect/sdk/routesapi"
	"github.com/prusa3d/prusa-connect/sdk/wire"
	"github.com/prusa3d/prusa-connect/sdk/wirerpc"
)

const (
	moduleName = "printables-collections"
	version    = extension.Version("0.5.1")
)

//go:embed openapi.json
var openAPI []byte

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	store := &libraryStore{}
	printing := &printService{}
	app := &server{store: store, printables: newPrintablesClient(), printing: printing}
	methods := wirerpc.Methods{
		wirerpc.MethodInfo: func(context.Context, wirerpc.Call) (any, error) {
			return routesapi.Describe(wirerpc.Info{
				Name: moduleName, Version: version, Contract: wirerpc.Contract,
				Serves: []wirerpc.Method{wirerpc.MethodConfigure},
			}, openAPI)
		},
		wirerpc.MethodConfigure: wirerpc.ConfigureGranted(func(_ context.Context, settings printSettings, grants wirerpc.Grants) error {
			if grants.Data == "" {
				return errors.New("the module needs its data directory")
			}
			if (settings.Binary != "" && !filepath.IsAbs(settings.Binary)) ||
				(settings.Profiles != "" && !filepath.IsAbs(settings.Profiles)) {
				return errors.New("slicer and profiles require absolute paths")
			}
			scratch, err := prepareScratch(grants.Data)
			if err != nil {
				return err
			}
			printing.settings = settings
			printing.scratch = scratch
			store.setDirectory(grants.Data)
			return nil
		}),
		wirerpc.MethodShutdown: func(context.Context, wirerpc.Call) (any, error) {
			return nil, nil
		},
		routesapi.MethodServe: routesapi.Serve(app.routes()),
	}
	conn, err := wirerpc.NewConn(stdio{}, wirerpc.Options{Role: wirerpc.RoleChild, Methods: methods})
	if err != nil {
		return err
	}
	app.parts.call = routesapi.NewClient(conn)
	printing.routes = app.parts.call
	printing.devices = deviceapi.NewClient(conn)
	printing.files = storageapi.NewClient(conn)
	line, err := (wire.Handshake{
		Protocol: wire.ProtocolMajor, MinMinor: wire.MinMinor, MaxMinor: wire.MaxMinor, Address: wire.StdioAddress,
	}).Line()
	if err != nil {
		return err
	}
	if _, err := os.Stdout.WriteString(line); err != nil {
		return err
	}
	return conn.Serve(ctx)
}

type stdio struct{}

func (stdio) Read(p []byte) (int, error)  { return os.Stdin.Read(p) }
func (stdio) Write(p []byte) (int, error) { return os.Stdout.Write(p) }
