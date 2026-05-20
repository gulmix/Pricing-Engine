package engine

import (
	"context"
	"sort"

	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/gulmix/pricing-engine/internal/repository"
	"github.com/shopspring/decimal"
)

type Evaluator struct {
	rules repository.RuleRepository
}

func NewEvaluator(rules repository.RuleRepository) *Evaluator {
	return &Evaluator{rules: rules}
}

func (e *Evaluator) Evaluator(ctx context.Context, item *domain.PriceListItem, evalCtx *domain.EvaluationContext) (*domain.EvaluationResult, error) {
	rules, err := e.rules.List(ctx, domain.RuleFilter{
		PriceListID: &evalCtx.PriceListID,
		ActiveOnly:  true,
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(rules, func(i, j int) bool {
		return rules[i].Priority > rules[j].Priority
	})

	currentPrice := item.BasePrice
	var applied []domain.AppliedRule
	nonStackableApplied := false
	for _, rule := range rules {
		if nonStackableApplied && !rule.Action.Stackable {
			continue
		}

		match, err := Eval(rule.ConditionTree, evalCtx)
		if err != nil || !match {
			continue
		}

		newPrice, delta, err := Apply(currentPrice, rule.Action)
		if err != nil {
			continue
		}

		applied = append(applied, domain.AppliedRule{
			RuleID:   rule.ID,
			Name:     rule.Name,
			Priority: rule.Priority,
			Delta:    delta,
		})

		currentPrice = newPrice

		if !rule.Action.Stackable {
			nonStackableApplied = true
		}
	}

	finalPrice := clamp(currentPrice, item.MinPrice, item.MaxPrice)

	return &domain.EvaluationResult{
		BasePrice:    item.BasePrice,
		FinalPrice:   finalPrice,
		AppliedRules: applied,
	}, nil
}

func clamp(price decimal.Decimal, min, max *decimal.Decimal) decimal.Decimal {
	if min != nil && price.LessThan(*min) {
		return *min
	}
	if max != nil && price.GreaterThan(*max) {
		return *max
	}
	return price
}
