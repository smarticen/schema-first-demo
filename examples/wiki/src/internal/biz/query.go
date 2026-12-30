package biz

import (
	"database/sql"
	"errors"
)

type queryRows[T any] struct {
	items []T
	err   error
}

func readRows[T any](items []T, err error) queryRows[T] {
	return queryRows[T]{items, err}
}

func (rows queryRows[T]) each(visit func(T) error) error {
	if rows.err != nil {
		return rows.err
	}
	for _, item := range rows.items {
		if err := visit(item); err != nil {
			return err
		}
	}
	return nil
}

func collect[R, T any](rows queryRows[R], convert func(R) (T, error)) ([]T, error) {
	return scanList(rows, convert, true)
}

func scanList[R, T any](rows queryRows[R], convert func(R) (T, error), keepPartial bool) ([]T, error) {
	var out []T
	err := rows.each(func(row R) error {
		v, err := convert(row)
		if err != nil {
			if !keepPartial {
				out = nil
			}
			return err
		}
		out = append(out, v)
		return nil
	})
	return out, err
}

func stringOr(notFound error) func(string, error) (string, error) {
	return func(v string, err error) (string, error) {
		if errors.Is(err, sql.ErrNoRows) {
			return v, notFound
		}
		return v, err
	}
}

func querySet(items []string, err error) (map[string]bool, error) {
	out := make(map[string]bool, len(items))
	for _, v := range items {
		out[v] = true
	}
	return out, err
}

func textParam(value string) sql.NullString { return sql.NullString{String: value, Valid: true} }
