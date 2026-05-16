package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

var ErrNotFound = errors.New("not found")

type ConditionOp string
type ActionType string

const (
	OpAND ConditionOp = "AND"
	OpOR  ConditionOp = "OR"
	OpNOT ConditionOp = "NOT"

	ActionDiscountPercent ActionType = "discount_percent"
	ActionDiscountAbs     ActionType = "discount_abs"
	ActionFixedPrice      ActionType = "fixed_price"
	ActionMultiplier      ActionType = "multiplier"
)

type ConditionNode struct {
	Op         ConditionOp      `json:"op,omitempty"`
	Conditions []*ConditionNode `json:"conditions,omitempty"`
	Field      string           `json:"field,omitempty"`
	Comparator string           `json:"comparator,omitempty"`
	Value      any              `json:"value,omitempty"`
}

type Action struct {
	Type      ActionType      `json:"type"`
	Value     decimal.Decimal `json:"value"`
	Stackable bool            `json:"stackable"`
}

type Rule struct {
	ID            uuid.UUID      `json:"id"`
	PriceListID   uuid.UUID      `json:"price_list_id"`
	Name          string         `json:"name"`
	Priority      int            `json:"priority"`
	ConditionTree *ConditionNode `json:"condition_tree"`
	Action        Action         `json:"action"`
	Active        bool           `json:"active"`
	Version       int            `json:"version"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

type CreateRuleInput struct {
	PriceListID   uuid.UUID      `json:"price_list_id" validate:"required"`
	Name          string         `json:"name" validate:"required,min=1,max=255"`
	Priority      int            `json:"priority"`
	ConditionTree *ConditionNode `json:"condition_tree" validate:"required"`
	Action        Action         `json:"action"         validate:"required"`
}

type UpdateRuleInput struct {
	Name          *string        `json:"name"`
	Priority      *int           `json:"priority"`
	ConditionTree *ConditionNode `json:"condition_tree"`
	Action        *Action        `json:"action"`
	Active        *bool          `json:"active"`
}

type RuleFilter struct {
	PriceListID *uuid.UUID
	ActiveOnly  bool
}
