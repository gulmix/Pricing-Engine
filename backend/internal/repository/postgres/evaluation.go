package postgres

import (
	"context"
	"encoding/json"

	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/jackc/pgx/v5/pgxpool"
)

type EvaluationRepo struct {
	db *pgxpool.Pool
}

func NewEvaluationRepo(db *pgxpool.Pool) *EvaluationRepo {
	return &EvaluationRepo{db: db}
}

func (r *EvaluationRepo) Create(ctx context.Context, l *domain.EvaluationLog) error {
	rules, err := json.Marshal(l.AppliedRules)
	if err != nil {
		return err
	}
	if l.AppliedRules == nil {
		rules = []byte("[]")
	}

	const q = `
		INSERT INTO evaluations
			(user_id, price_list_id, sku, base_price, final_price, currency, applied_rules, cache_hit)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

	_, err = r.db.Exec(ctx, q,
		l.UserID, l.PriceListID, l.SKU, l.BasePrice, l.FinalPrice, l.Currency, rules, l.CacheHit)
	return err
}

func (r *EvaluationRepo) List(ctx context.Context, limit int) ([]*domain.EvaluationLog, error) {
	const q = `
		SELECT id, user_id, price_list_id, sku, base_price, final_price,
		       currency, applied_rules, cache_hit, created_at
		FROM evaluations
		ORDER BY created_at DESC
		LIMIT $1`

	rows, err := r.db.Query(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]*domain.EvaluationLog, 0, limit)
	for rows.Next() {
		var l domain.EvaluationLog
		var rules []byte

		if err := rows.Scan(
			&l.ID, &l.UserID, &l.PriceListID, &l.SKU, &l.BasePrice, &l.FinalPrice,
			&l.Currency, &rules, &l.CacheHit, &l.CreatedAt,
		); err != nil {
			return nil, err
		}

		if err := json.Unmarshal(rules, &l.AppliedRules); err != nil {
			return nil, err
		}
		out = append(out, &l)
	}
	return out, rows.Err()
}

func (r *EvaluationRepo) Stats(ctx context.Context) (*domain.EvaluationStats, error) {
	const q = `
		SELECT
			COUNT(*),
			COALESCE(AVG(CASE WHEN cache_hit THEN 1.0 ELSE 0.0 END), 0)
		FROM evaluations
		WHERE created_at > NOW() - INTERVAL '24 hours'`

	var s domain.EvaluationStats
	if err := r.db.QueryRow(ctx, q).Scan(&s.Total24h, &s.CacheHitRate); err != nil {
		return nil, err
	}
	return &s, nil
}
