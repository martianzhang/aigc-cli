package chat

import (
	"strings"
	"testing"

	"github.com/martianzhang/aigc-cli/internal/agent"
	"github.com/martianzhang/aigc-cli/internal/types"
)

func TestRemainingContextTokens(t *testing.T) {
	settings := agent.Settings{Window: 8192, ReserveTokens: 2048}
	history := []types.ChatMessage{{Role: "system", Content: strings.Repeat("a", 4000)}}

	got := remainingContextTokens(history, nil, 0, settings)
	if !got.Known {
		t.Fatal("remainingContextTokens() unknown, want a known window")
	}
	if got.Tokens <= 0 {
		t.Fatalf("remainingContextTokens() = %d, want a positive budget", got.Tokens)
	}

	if got := remainingContextTokens(history, nil, 0, agent.Settings{}); got.Known {
		t.Error("remainingContextTokens() known without a window")
	}

	big := []types.ChatMessage{{Role: "system", Content: strings.Repeat("a", 40000)}}
	if got := remainingContextTokens(big, nil, 0, settings); !got.Known || got.Tokens != 0 {
		t.Errorf("remainingContextTokens(over budget) = %+v, want known and 0", got)
	}
}

func TestBudgetSafetyMargin(t *testing.T) {
	cases := []struct {
		window int
		want   int
	}{
		{0, 0},
		{1000, 256},
		{8192, 819},
		{128000, 2048},
	}
	for _, tc := range cases {
		if got := budgetSafetyMargin(tc.window); got != tc.want {
			t.Errorf("budgetSafetyMargin(%d) = %d, want %d", tc.window, got, tc.want)
		}
	}
}
