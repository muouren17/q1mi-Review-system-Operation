//go:build wireinject
// +build wireinject

// The build tag makes sure the stub is not built in the final build.

package main

import (
	"log/slog"

	"operation-service/internal/biz"
	"operation-service/internal/conf"
	"operation-service/internal/data"
	"operation-service/internal/server"
	"operation-service/internal/service"

	"github.com/go-kratos/kratos/v3"
	"github.com/google/wire"
)

// wireApp initializes the Kratos application.
func wireApp(*conf.Server, *conf.Registry, *conf.Data, *slog.Logger) (*kratos.App, func(), error) {
	panic(wire.Build(data.ProviderSet, biz.ProviderSet, service.ProviderSet, server.ProviderSet, newApp))
}
