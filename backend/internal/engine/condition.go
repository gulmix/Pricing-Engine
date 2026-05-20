package engine

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/shopspring/decimal"
)

func Eval(node *domain.ConditionNode, ctx *domain.EvaluationContext) (bool, error) {
	if node == nil {
		return true, nil
	}

	switch node.Op {
	case domain.OpAND:
		for _, child := range node.Conditions {
			ok, err := Eval(child, ctx)
			if err != nil || !ok {
				return false, err
			}
		}
		return true, nil
	case domain.OpOR:
		for _, child := range node.Conditions {
			ok, err := Eval(child, ctx)
			if err != nil {
				return false, err
			}
			if ok {
				return true, nil
			}
		}
		return false, nil
	case domain.OpNOT:
		if len(node.Conditions) != 1 {
			return false, fmt.Errorf("NOT node must have exactly 1 child")
		}
		ok, err := Eval(node.Conditions[0], ctx)
		return !ok, err
	default:
		return evalLeaf(node, ctx)
	}
}

func evalLeaf(node *domain.ConditionNode, ctx *domain.EvaluationContext) (bool, error) {
	actual, err := resolveField(node.Field, ctx)
	if err != nil {
		return false, err
	}
	return compare(actual, node.Comparator, node.Value)
}

func resolveField(field string, ctx *domain.EvaluationContext) (any, error) {
	parts := strings.SplitN(field, ".", 2)
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid field path: %s", field)
	}
	switch parts[0] {
	case "client":
		return fieldOf(ctx.Client, parts[1])
	case "order":
		return fieldOf(ctx.Order, parts[1])
	default:
		return nil, fmt.Errorf("unknown field namespace: %s", parts[0])
	}
}

func fieldOf(obj any, name string) (any, error) {
	v := reflect.ValueOf(obj)
	title := snakeToTitle(name)
	f := v.FieldByName(title)
	if !f.IsValid() {
		return nil, fmt.Errorf("unknown field: %s", name)
	}
	return f.Interface(), nil
}

func compare(actual any, op string, expected any) (bool, error) {
	aNum, aOk := toDecimal(actual)
	eNum, eOk := toDecimal(expected)

	if aOk && eOk {
		switch op {
		case "eq":
			return aNum.Equal(eNum), nil
		case "neq":
			return !aNum.Equal(eNum), nil
		case "gt":
			return aNum.GreaterThan(eNum), nil
		case "gte":
			return aNum.GreaterThanOrEqual(eNum), nil
		case "lt":
			return aNum.LessThan(eNum), nil
		case "lte":
			return aNum.LessThanOrEqual(eNum), nil
		}
	}

	aStr := fmt.Sprintf("%v", actual)
	switch op {
	case "eq":
		return aStr == fmt.Sprintf("%v", expected), nil
	case "neq":
		return aStr != fmt.Sprintf("%v", expected), nil
	case "in":
		return inList(aStr, expected), nil
	case "not_in":
		return !inList(aStr, expected), nil
	}

	return false, fmt.Errorf("unsupported comparator: %s", op)
}

func toDecimal(v any) (decimal.Decimal, bool) {
	switch x := v.(type) {
	case decimal.Decimal:
		return x, true
	case float64:
		return decimal.NewFromFloat(x), true
	case int:
		return decimal.NewFromInt(int64(x)), true
	case int64:
		return decimal.NewFromInt(x), true
	case string:
		d, err := decimal.NewFromString(x)
		return d, err == nil
	}
	return decimal.Zero, false
}

func inList(val string, list any) bool {
	switch l := list.(type) {
	case []any:
		for _, item := range l {
			if fmt.Sprintf("%v", item) == val {
				return true
			}
		}
	case []string:
		for _, item := range l {
			if item == val {
				return true
			}
		}
	}
	return false
}

func snakeToTitle(s string) string {
	parts := strings.Split(s, "_")
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, "")
}
