// JI-Collections is a Prusa Connect Local module.
package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/signal"

	"github.com/prusa3d/prusa-connect/sdk/extension"
	"github.com/prusa3d/prusa-connect/sdk/routesapi"
	"github.com/prusa3d/prusa-connect/sdk/wire"
	"github.com/prusa3d/prusa-connect/sdk/wirerpc"
)

const (
	moduleName = "printables-collections"
	version    = extension.Version("0.2.2")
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
	app := &server{store: store, printables: newPrintablesClient()}
	methods := wirerpc.Methods{
		wirerpc.MethodInfo: func(context.Context, wirerpc.Call) (any, error) {
			return routesapi.Describe(wirerpc.Info{
				Name: moduleName, Version: version, Contract: wirerpc.Contract,
				Serves: []wirerpc.Method{wirerpc.MethodConfigure},
			}, openAPI)
		},
		wirerpc.MethodConfigure: wirerpc.ConfigureGranted(func(_ context.Context, _ struct{}, grants wirerpc.Grants) error {
			if grants.Data == "" {
				return errors.New("the module needs its data directory")
			}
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
