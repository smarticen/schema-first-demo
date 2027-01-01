package domain

import (
	"context"
	"github.com/google/wire"
)

// ProviderSet wires the domain and worker dependencies.
var ProviderSet = wire.NewSet(
	NewApplicationRuntimes,
	NewSpaceUsecase,
	wire.Bind(new(SpaceActions), new(*SpaceUsecase)),
	NewMetaSchemaUsecase,
	wire.Bind(new(MetaSchemaActions), new(*MetaSchemaUsecase)),
	NewSourceUsecase,
	wire.Bind(new(SourceActions), new(*SourceUsecase)),
	NewWikiPageUsecase,
	wire.Bind(new(WikiPageActions), new(*WikiPageUsecase)),
)

// Dependencies contains the services and persistence ports available to the
// application. Wire builds them before entering the application constructor.
type Dependencies struct {
	Statements  Statements
	ReaderLists ReaderLists

	Space     SpaceActions
	SpaceRepo SpaceRepo

	MetaSchema     MetaSchemaActions
	MetaSchemaRepo MetaSchemaRepo

	Source     SourceActions
	SourceRepo SourceRepo

	WikiPage     WikiPageActions
	WikiPageRepo WikiPageRepo
}

type Factory func(Dependencies) Application

func ProvideApplication(build Factory, deps Dependencies) Application {
	return build(deps)
}

type scopeVisibleSourcesKey struct{}

func WithVisibleSources(ctx context.Context, value string) context.Context {
	return context.WithValue(ctx, scopeVisibleSourcesKey{}, value)
}

func VisibleSources(ctx context.Context) string {
	value, _ := ctx.Value(scopeVisibleSourcesKey{}).(string)
	return value
}

type scopeVisibleSpacesKey struct{}

func WithVisibleSpaces(ctx context.Context, value string) context.Context {
	return context.WithValue(ctx, scopeVisibleSpacesKey{}, value)
}

func VisibleSpaces(ctx context.Context) string {
	value, _ := ctx.Value(scopeVisibleSpacesKey{}).(string)
	return value
}

type scopeVisibleWikiPagesKey struct{}

func WithVisibleWikiPages(ctx context.Context, value string) context.Context {
	return context.WithValue(ctx, scopeVisibleWikiPagesKey{}, value)
}

func VisibleWikiPages(ctx context.Context) string {
	value, _ := ctx.Value(scopeVisibleWikiPagesKey{}).(string)
	return value
}
