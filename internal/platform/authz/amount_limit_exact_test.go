package authz

import (
	"context"
	"testing"
)

func TestAmountLimitComparesExactMinorUnits(t *testing.T) {
	// 2^53 + 1 minor units is the first integer a float64 cannot represent, so a
	// float-backed limit would silently round it down and let the amount through.
	const beyondFloatPrecision int64 = 9_007_199_254_740_993

	service, _ := policyTestService(t, AmountLimitPolicy{
		PolicyName: "test.amount.exact",
		Permission: PermissionAccessManage,
		ExemptRole: adminRole,
		Limit:      beyondFloatPrecision - 1,
	})

	cashier := Principal{PublicID: "staff-1", Role: "staff"}
	if decision := service.Can(context.Background(), cashier, PermissionAccessManage, Resource{
		ResourceAmount: beyondFloatPrecision - 1,
	}); !decision.Allowed {
		t.Fatalf("amount equal to the limit must be allowed: %+v", decision)
	}
	if decision := service.Can(context.Background(), cashier, PermissionAccessManage, Resource{
		ResourceAmount: beyondFloatPrecision,
	}); decision.Allowed {
		t.Fatalf("one minor unit over the limit must be denied: %+v", decision)
	}
}

func TestAmountLimitRefusesFloatResources(t *testing.T) {
	// A float resource cannot carry minor units exactly, so the policy abstains
	// instead of guessing which way it rounded.
	service, _ := policyTestService(t, AmountLimitPolicy{
		PolicyName: "test.amount.float",
		Permission: PermissionAccessManage,
		ExemptRole: adminRole,
		Limit:      1_000_000,
	})
	cashier := Principal{PublicID: "staff-1", Role: "staff"}
	if decision := service.Can(context.Background(), cashier, PermissionAccessManage, Resource{
		ResourceAmount: 50_000_000.0,
	}); !decision.Allowed {
		t.Fatalf("float amount must not be judged by an exact limit: %+v", decision)
	}
}
