package biz

import (
	"database/sql"
	"errors"
	"math"

	"github.com/samber/lo"
)

// SQL COUNT returns int64. Reject counts that the API cannot represent.
func queryCount(n int64, err error) (int32, error) {
	if err != nil {
		return 0, err
	}
	if n < 0 || n > math.MaxInt32 {
		return 0, errors.New("query count outside the API range")
	}
	return int32(n), nil
}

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

func (rows queryRows[T]) visit(visit func(T)) error {
	return rows.each(func(item T) error {
		visit(item)
		return nil
	})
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

// A failed read never exposes partially populated rows.
func queryMap[R any, K comparable, V any](rows queryRows[R], pair func(R) (K, V)) (map[K]V, error) {
	if rows.err != nil {
		return map[K]V{}, rows.err
	}
	return lo.SliceToMap(rows.items, pair), nil
}

func querySet(items []string, err error) (map[string]bool, error) {
	return lo.SliceToMap(items, func(v string) (string, bool) { return v, true }), err
}

func textParam(value string) sql.NullString { return sql.NullString{String: value, Valid: true} }
