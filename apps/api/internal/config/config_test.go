package config

import "testing"

func TestDefaultPDFConcurrencyLeavesHalfTheCores(t *testing.T) {
	for cpus, want := range map[int]int{1: 1, 2: 1, 3: 1, 4: 2, 8: 4} {
		if got := defaultPDFConcurrency(cpus); got != want {
			t.Errorf("%d cores: %d conversions, want %d", cpus, got, want)
		}
	}
}

func TestSupportNotifyChatFallsBackToAlertsChat(t *testing.T) {
	cases := []struct {
		name, alerts, support, want string
	}{
		{"only alerts chat", "-100111", "", "-100111"},
		{"support chat wins", "-100111", "-100222", "-100222"},
		{"neither", "", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("TELEGRAM_CHAT_ID", c.alerts)
			t.Setenv("SUPPORT_NOTIFY_CHAT_ID", c.support)
			if got := Load().SupportNotifyChatID; got != c.want {
				t.Errorf("SupportNotifyChatID = %q, want %q", got, c.want)
			}
		})
	}
}

func TestBudgetSettings(t *testing.T) {
	for _, key := range []string{"AI_MONTHLY_BUDGET_RUB", "AI_MONTHLY_TOKEN_LIMIT", "AI_PRICE_RUB_PER_1K_TOKENS"} {
		t.Setenv(key, "0")
	}
	for _, key := range []string{"AI_MONTHLY_BUDGET_RUB", "AI_MONTHLY_TOKEN_LIMIT", "AI_PRICE_RUB_PER_1K_TOKENS"} {
		for _, value := range []string{"-1", "10 000", "NaN", "Inf", "999999999999999999999999999", ""} {
			t.Setenv(key, value)
			if Load().AIBudgetInvalid != key {
				t.Fatalf("accepted %s=%q", key, value)
			}
		}
		t.Setenv(key, "0")
	}
	t.Setenv("AI_PRICE_RUB_PER_1K_TOKENS", "0,25")
	t.Setenv("AI_MONTHLY_BUDGET_RUB", "100 # pilot")
	t.Setenv("AI_MONTHLY_TOKEN_LIMIT", "5000")
	if c := Load(); c.AIBudgetInvalid != "" || c.AIMonthlyBudgetRub != 100 || c.AIPriceRubPer1K != 0.25 || c.AIMonthlyTokenLimit != 5000 {
		t.Fatal("valid budget rejected")
	}
}
