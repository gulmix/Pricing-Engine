package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type PriceListRepo struct {
	db *pgxpool.Pool
}

func NewPriceListRepo(db *pgxpool.Pool) *PriceListRepo {
	return &PriceListRepo{db: db}
}

func (r *PriceListRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.PriceList, error) {
	const q = `
		SELECT id, client_id, name, currency, valid_from,
		valid_to, created_at, updated_at
		FROM price_lists WHERE id = $1`
	return scanPriceList(r.db.QueryRow(ctx, q, id))
}

func (r *PriceListRepo) List(ctx context.Context, clientID *uuid.UUID) ([]*domain.PriceList, error) {
	const q = `
		SELECT id, client_id, name, currency, valid_from, valid_to, created_at, updated_at
		FROM price_lists
		WHERE ($1::uuid IS NULL OR client_id = $1)
		ORDER BY created_at DESC`

	rows, err := r.db.Query(ctx, q, clientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*domain.PriceList
	for rows.Next() {
		pl, err := scanPriceList(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, pl)
	}
	return out, rows.Err()
}

func (r *PriceListRepo) GetItemBySKU(ctx context.Context, priceListID uuid.UUID, sku string) (*domain.PriceListItem, error) {
	const q = `
		SELECT id, price_list_id, sku, base_price,
		min_price, max_price
		FROM price_list_items
		WHERE price_list_id = $1 AND sku = $2`

	row := r.db.QueryRow(ctx, q, priceListID, sku)
	return scanItem(row)
}

func (r *PriceListRepo) Create(ctx context.Context, in domain.CreatePriceListInput) (*domain.PriceList, error) {
	const q = `
        INSERT INTO price_lists (client_id, name, currency, valid_from, valid_to)
        VALUES ($1, $2, $3, $4, $5)
        RETURNING id, client_id, name, currency, valid_from, valid_to, created_at, updated_at`

	return scanPriceList(r.db.QueryRow(ctx, q,
		in.ClientID, in.Name, in.Currency, in.ValidFrom, in.ValidTo))
}

func (r *PriceListRepo) Update(ctx context.Context, id uuid.UUID, in domain.UpdatePriceListInput) (*domain.PriceList, error) {
	const q = `
		UPDATE price_lists
		SET
			name      = COALESCE($2, name),
			currency  = COALESCE($3, currency),
			valid_from = COALESCE($4, valid_from),
			valid_to   = COALESCE($5, valid_to),
			updated_at = NOW()
		WHERE id = $1
		RETURNING id, client_id, name, currency, valid_from, valid_to, created_at, updated_at`

	row := r.db.QueryRow(ctx, q, id, in.Name, in.Currency, in.ValidFrom, in.ValidTo)
	return scanPriceList(row)
}

func (r *PriceListRepo) Delete(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Exec(ctx, `DELETE FROM price_lists WHERE id = $1`, id)
	return err
}

func (r *PriceListRepo) ListItems(ctx context.Context, priceListID uuid.UUID) ([]*domain.PriceListItem, error) {
	const q = `
		SELECT id, price_list_id, sku, base_price, min_price, max_price
		FROM price_list_items
		WHERE price_list_id = $1
		ORDER BY sku`

	rows, err := r.db.Query(ctx, q, priceListID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*domain.PriceListItem
	for rows.Next() {
		item, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *PriceListRepo) CreateItem(ctx context.Context, priceListID uuid.UUID, in domain.CreatePriceListItemInput) (*domain.PriceListItem, error) {
	const q = `
		INSERT INTO price_list_items (price_list_id, sku, base_price, min_price, max_price)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, price_list_id, sku, base_price, min_price, max_price`

	row := r.db.QueryRow(ctx, q, priceListID, in.SKU, in.BasePrice, in.MinPrice, in.MaxPrice)
	return scanItem(row)
}

func (r *PriceListRepo) DeleteItem(ctx context.Context, itemID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `DELETE FROM price_list_items WHERE id = $1`, itemID)
	return err
}

func scanItem(row interface{ Scan(...any) error }) (*domain.PriceListItem, error) {
	var item domain.PriceListItem
	var minP, maxP *string

	err := row.Scan(&item.ID, &item.PriceListID, &item.SKU, &item.BasePrice, &minP, &maxP)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	if minP != nil {
		d, _ := decimal.NewFromString(*minP)
		item.MinPrice = &d
	}
	if maxP != nil {
		d, _ := decimal.NewFromString(*maxP)
		item.MaxPrice = &d
	}
	return &item, nil
}

func scanPriceList(row interface{ Scan(...any) error }) (*domain.PriceList, error) {
	var pl domain.PriceList
	err := row.Scan(&pl.ID, &pl.ClientID, &pl.Name, &pl.Currency, &pl.ValidFrom, &pl.ValidTo, &pl.CreatedAt, &pl.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return &pl, err
}
