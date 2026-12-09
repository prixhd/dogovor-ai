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
