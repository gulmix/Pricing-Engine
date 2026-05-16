package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type RuleRepo struct {
	db *pgxpool.Pool
}

func NewRuleRepo(db *pgxpool.Pool) *RuleRepo {
	return &RuleRepo{db: db}
}

func (r *RuleRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Rule, error) {
	const q = `
		SELECT  id, price_list_id, name, priority,
				condition_tree, action, active, version,
				created_at, updated_at
		FROM rules WHERE id = $1`

	row := r.db.QueryRow(ctx, q, id)
	return scanRule(row)
}

func (r *RuleRepo) List(ctx context.Context, f domain.RuleFilter) ([]*domain.Rule, error) {
	q := `
		SELECT  id, price_list_id, name, priority,
				condition_tree, action, active, version,
				created_at, updated_at
		FROM rules WHERE 1=1`
	args := []any{}

	if f.PriceListID != nil {
		args = append(args, *f.PriceListID)
		q += ` AND price_list_id = $` + itoa(len(args))
	}

	if f.ActiveOnly {
		q += ` AND active = TRUE`
	}

	q += ` ORDER BY priority DESC, created_at ASC`

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*domain.Rule
	for rows.Next() {
		rule, err := scanRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rule)
	}
	return out, rows.Err()
}

func (r *RuleRepo) Create(ctx context.Context, in domain.CreateRuleInput) (*domain.Rule, error) {
	condJSON, err := json.Marshal(in.ConditionTree)
	if err != nil {
		return nil, err
	}
	actJSON, err := json.Marshal(in.Action)
	if err != nil {
		return nil, err
	}

	const q = `
		INSERT INTO rules (price_list_id, name, priority,
		condition_tree, action)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING 	id, price_list_id, name, priority,
					condition_tree, action, active, version,
					created_at, updated_at`

	row := r.db.QueryRow(ctx, q, in.PriceListID, in.Name, in.Priority, condJSON, actJSON)

	return scanRule(row)
}

func (r *RuleRepo) Update(ctx context.Context, id uuid.UUID, in domain.UpdateRuleInput) (*domain.Rule, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	current, err := scanRule(tx.QueryRow(ctx,
		`SELECT id, price_list_id, name, priority,
		condition_tree, action, active, version,
				created_at, updated_at FROM rules WHERE id = $1 FOR UPDATE`, id))
	if err != nil {
		return nil, err
	}

	snapshot, _ := json.Marshal(current)
	_, err = tx.Exec(ctx,
		`INSERT INTO rules_audit (rule_id, version,
		snapshot) VALUES ($1, $2, $3)`,
		id, current.Version, snapshot)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	newName := current.Name
	newPriority := current.Priority
	newActive := current.Active
	newCond := current.ConditionTree
	newAct := current.Action

	if in.Name != nil {
		newName = *in.Name
	}
	if in.Priority != nil {
		newPriority = *in.Priority
	}
	if in.Active != nil {
		newActive = *in.Active
	}
	if in.ConditionTree != nil {
		newCond = in.ConditionTree
	}
	if in.Action != nil {
		newAct = *in.Action
	}

	condJSON, _ := json.Marshal(newCond)
	actJSON, _ := json.Marshal(newAct)

	const upd = `
        UPDATE rules
        SET name=$2, priority=$3, active=$4, condition_tree=$5, action=$6,
            version=version+1, updated_at=$7
        WHERE id=$1
        RETURNING id, price_list_id, name, priority,
                  condition_tree, action, active, version, created_at, updated_at`

	updated, err := scanRule(tx.QueryRow(ctx, upd,
		id, newName, newPriority, newActive, condJSON, actJSON, now))
	if err != nil {
		return nil, err
	}

	return updated, tx.Commit(ctx)
}

func (r *RuleRepo) Delete(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Exec(ctx, `UPDATE rules SET active=FALSE WHERE id=$1`, id)
	return err
}

func scanRule(row interface {
	Scan(...any) error
}) (*domain.Rule, error) {
	var rule domain.Rule
	var condRaw, actRaw []byte

	err := row.Scan(
		&rule.ID, &rule.PriceListID, &rule.Name, &rule.Priority,
		&condRaw, &actRaw, &rule.Active, &rule.Version,
		&rule.CreatedAt, &rule.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	if err := json.Unmarshal(condRaw, &rule.ConditionTree); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(actRaw, &rule.Action); err != nil {
		return nil, err
	}
	return &rule, nil
}

func itoa(n int) string {
	return strconv.Itoa(n)
}
