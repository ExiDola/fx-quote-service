package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"fxquotes/internal/domain"
)

const columns = `id::text, base, quote, status, price::text, rate_date, error, attempts, created_at, updated_at`

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, pair domain.Pair) (domain.Update, error) {
	return insert(ctx, r.pool, pair)
}

func (r *Repository) CreateIdempotent(ctx context.Context, key string, pair domain.Pair) (domain.Update, bool, error) {
	var (
		update   domain.Update
		replayed bool
	)
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, key); err != nil {
			return fmt.Errorf("lock idempotency key: %w", err)
		}

		var id string
		err := tx.QueryRow(ctx, `SELECT update_id::text FROM idempotency_keys WHERE key = $1`, key).Scan(&id)
		switch {
		case err == nil:
			update, err = getByID(ctx, tx, id)
			if err != nil {
				return err
			}
			if update.Pair != pair {
				return domain.ErrIdempotencyConflict
			}
			replayed = true
			return nil
		case !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("find idempotency key: %w", err)
		}

		update, err = insert(ctx, tx, pair)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO idempotency_keys (key, update_id) VALUES ($1, $2)`, key, update.ID); err != nil {
			return fmt.Errorf("save idempotency key: %w", err)
		}
		return nil
	})
	if err != nil {
		return domain.Update{}, false, err
	}
	return update, replayed, nil
}

func (r *Repository) GetByID(ctx context.Context, id string) (domain.Update, error) {
	return getByID(ctx, r.pool, id)
}

func (r *Repository) GetLatest(ctx context.Context, pair domain.Pair) (domain.Update, error) {
	return scan(r.pool.QueryRow(ctx, `SELECT `+columns+` FROM quote_updates
		WHERE base = $1 AND quote = $2 AND status = 'done'
		ORDER BY updated_at DESC LIMIT 1`, string(pair.Base), string(pair.Quote)))
}

func (r *Repository) Claim(ctx context.Context, limit int, lockTimeout time.Duration) ([]domain.Update, error) {
	rows, err := r.pool.Query(ctx, `UPDATE quote_updates
		SET status = 'processing', attempts = attempts + 1, locked_at = now(), updated_at = now()
		WHERE id IN (
			SELECT id FROM quote_updates
			WHERE (status = 'pending' AND next_attempt_at <= now())
			   OR (status = 'processing' AND locked_at < now() - make_interval(secs => $2))
			ORDER BY created_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		RETURNING `+columns, limit, lockTimeout.Seconds())
	if err != nil {
		return nil, fmt.Errorf("claim updates: %w", err)
	}
	defer rows.Close()

	var updates []domain.Update
	for rows.Next() {
		update, err := scan(rows)
		if err != nil {
			return nil, err
		}
		updates = append(updates, update)
	}
	return updates, rows.Err()
}

func (r *Repository) Complete(ctx context.Context, id string, attempt int, price string, rateDate time.Time) error {
	return r.finish(ctx, `UPDATE quote_updates
		SET status = 'done', price = $3::text::numeric, rate_date = $4, error = NULL, locked_at = NULL, updated_at = now()
		WHERE id = $1 AND attempts = $2 AND status = 'processing'`, id, attempt, price, rateDate)
}

func (r *Repository) Retry(ctx context.Context, id string, attempt int, reason string, delay time.Duration) error {
	return r.finish(ctx, `UPDATE quote_updates
		SET status = 'pending', error = $3, locked_at = NULL, updated_at = now(),
		    next_attempt_at = now() + make_interval(secs => $4)
		WHERE id = $1 AND attempts = $2 AND status = 'processing'`, id, attempt, reason, delay.Seconds())
}

func (r *Repository) Fail(ctx context.Context, id string, attempt int, reason string) error {
	return r.finish(ctx, `UPDATE quote_updates
		SET status = 'failed', error = $3, locked_at = NULL, updated_at = now()
		WHERE id = $1 AND attempts = $2 AND status = 'processing'`, id, attempt, reason)
}

func (r *Repository) finish(ctx context.Context, query string, args ...any) error {
	tag, err := r.pool.Exec(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("finish update: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrStaleJob
	}
	return nil
}

func insert(ctx context.Context, q querier, pair domain.Pair) (domain.Update, error) {
	return scan(q.QueryRow(ctx, `INSERT INTO quote_updates (base, quote) VALUES ($1, $2) RETURNING `+columns,
		string(pair.Base), string(pair.Quote)))
}

func getByID(ctx context.Context, q querier, id string) (domain.Update, error) {
	return scan(q.QueryRow(ctx, `SELECT `+columns+` FROM quote_updates WHERE id = $1`, id))
}

func scan(row pgx.Row) (domain.Update, error) {
	var u domain.Update
	err := row.Scan(&u.ID, &u.Pair.Base, &u.Pair.Quote, &u.Status, &u.Price, &u.RateDate,
		&u.Error, &u.Attempts, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Update{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Update{}, fmt.Errorf("scan update: %w", err)
	}
	return u, nil
}
