package order

import (
	"fmt"
	"testing"
)

// TestCanTransitionEveryPair checks all 9 × 9 × 4 combinations against the
// expected PLAN §6.4 table, so any change to the machine is deliberate.
func TestCanTransitionEveryPair(t *testing.T) {
	allowed := map[string]bool{
		"PENDING_PAYMENT>PAYMENT_SUBMITTED|CUSTOMER":       true,
		"PENDING_PAYMENT>CANCELLED|ADMIN":                  true,
		"PENDING_PAYMENT>CANCELLED|SYSTEM":                 true,
		"PAYMENT_SUBMITTED>PAYMENT_VERIFIED|ADMIN_PAYMENT": true,
		"PAYMENT_SUBMITTED>PAYMENT_REJECTED|ADMIN_PAYMENT": true,
		"PAYMENT_SUBMITTED>CANCELLED|ADMIN":                true,
		"PAYMENT_VERIFIED>CONFIRMED|ADMIN":                 true,
		"PAYMENT_VERIFIED>CONFIRMED|ADMIN_PAYMENT":         true,
		"PAYMENT_VERIFIED>CANCELLED|ADMIN":                 true,
		"CONFIRMED>PROCESSING|ADMIN":                       true,
		"CONFIRMED>CANCELLED|ADMIN":                        true,
		"PROCESSING>SHIPPED|ADMIN":                         true,
		"PROCESSING>CANCELLED|ADMIN":                       true,
		"SHIPPED>DELIVERED|ADMIN":                          true,
	}
	actors := []Actor{ActorCustomer, ActorAdmin, ActorAdminPayment, ActorSystem}
	checked := 0
	for _, from := range AllStatuses {
		for _, to := range AllStatuses {
			for _, a := range actors {
				key := fmt.Sprintf("%s>%s|%s", from, to, a)
				if got, want := CanTransition(from, to, a), allowed[key]; got != want {
					t.Errorf("CanTransition(%s) = %v, want %v", key, got, want)
				}
				checked++
			}
		}
	}
	if checked != 9*9*4 {
		t.Fatalf("checked %d combinations", checked)
	}
}

func TestPatchCannotFakePaymentDecisions(t *testing.T) {
	for _, to := range []string{StatusPaymentVerified, StatusPaymentRejected, StatusPaymentSubmitted} {
		for _, from := range AllStatuses {
			if CanTransition(from, to, ActorAdmin) {
				t.Errorf("ADMIN (PATCH) must not move %s → %s", from, to)
			}
		}
	}
}

func TestTerminalStatuses(t *testing.T) {
	for _, s := range AllStatuses {
		next := append(append(NextStatuses(s, ActorAdmin), NextStatuses(s, ActorAdminPayment)...),
			append(NextStatuses(s, ActorCustomer), NextStatuses(s, ActorSystem)...)...)
		if IsTerminal(s) != (len(next) == 0) {
			t.Errorf("%s: terminal=%v but next=%v", s, IsTerminal(s), next)
		}
	}
	if got := NextStatuses(StatusConfirmed, ActorAdmin); len(got) != 2 || got[0] != StatusProcessing || got[1] != StatusCancelled {
		t.Fatalf("next from CONFIRMED = %v", got)
	}
}

func TestActorType(t *testing.T) {
	if ActorAdminPayment.ActorType() != "ADMIN" || ActorSystem.ActorType() != "SYSTEM" || ActorCustomer.ActorType() != "CUSTOMER" {
		t.Fatal("actor_type mapping")
	}
}
