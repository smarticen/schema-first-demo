package data

import (
	"errors"
	"strings"

	"example.com/wiki/internal/domain"
	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/google/wire"
	"github.com/jackc/pgx/v5/pgconn"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// ProviderSet is data providers.
var ProviderSet = wire.NewSet(
	NewData,
	wire.Bind(new(domain.Transaction), new(*Data)),
	NewSpaceRepo,
	NewMetaSchemaRepo,
	NewSourceRepo,
	NewWikiPageRepo,
	NewReaderLists,
)

func uniqueViolation(err error) bool {
	if e, ok := errors.AsType[*sqlite.Error](err); ok {
		return e.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE
	}
	e, ok := errors.AsType[*pgconn.PgError](err)
	return ok && e.Code == "23505"
}

// The database arbitrates concurrent writes. Do not read the parent before
// writing or expose the driver's duplicate value in a public error.
func resourceWriteError(err error, deleting bool, invalid error) error {
	e, ok := errors.AsType[*pgconn.PgError](err)
	if !ok {
		return err
	}
	switch e.Code {
	case "23503":
		if !strings.HasPrefix(e.ConstraintName, "sf_ref__") {
			return err
		}
		if deleting {
			return kratoserrors.Conflict("REFERENCE_IN_USE", "resource is referenced by an active record")
		}
		return kratoserrors.BadRequest("REFERENCE_MISSING", "referenced resource does not exist")
	case "23514":
		if strings.HasPrefix(e.ConstraintName, "sf_required__") {
			return kratoserrors.BadRequest("REFERENCE_MISSING", "referenced resource does not exist")
		}
	case "23505":
		if strings.HasPrefix(e.ConstraintName, "sf_unique__") {
			return kratoserrors.Conflict("REFERENCE_DUPLICATE", "relationship already exists")
		}
		return invalid
	}
	return err
}
