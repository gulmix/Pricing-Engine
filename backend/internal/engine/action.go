package engine

import (
	"fmt"

	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/shopspring/decimal"
)

func Apply(base decimal.Decimal, action domain.Action) (price decimal.Decimal, delta decimal.Decimal, err error) {
	switch action.Type {
	case domain.ActionDiscountPercent:
		factor := decimal.NewFromInt(1).Sub(action.Value.Div(decimal.NewFromInt(100)))
		price = base.Mul(factor).Round(6)
		delta = price.Sub(base)

	case domain.ActionDiscountAbs:
		price = base.Sub(action.Value).Round(6)
		delta = price.Sub(base)

	case domain.ActionFixedPrice:
		price = action.Value
		delta = price.Sub(base)

	case domain.ActionMultiplier:
		price = base.Mul(action.Value).Round(6)
		delta = price.Sub(base)

	default:
		return decimal.Zero, decimal.Zero, fmt.Errorf("unknown action type: %s", action.Type)
	}

	return price, delta, nil
}
