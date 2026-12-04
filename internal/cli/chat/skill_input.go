package chat

import (
	"strings"

	"github.com/martianzhang/aigc-cli/internal/skill"
	"github.com/martianzhang/aigc-cli/internal/types"
)

// expandUserInput applies /skill:<name> expansion before @file mentions, so
// arguments after the skill name can still reference local files.
func expandUserInput(text string, deny []string) (string, []types.ChatImage, []string) {
	return expandUserInputBudget(text, deny, -1)
}

// expandUserInputBudget is expandUserInput with a context budget for inlined
// files. maxTokens < 0 keeps the legacy byte cap.
func expandUserInputBudget(text string, deny []string, maxTokens int) (string, []types.ChatImage, []string) {
	if strings.HasPrefix(text, "/skill:") {
		skills, diags := discoverSkills()
		logSkillDiagnostics(diags)
		if expanded, ok := skill.ExpandCommand(skills, text); ok {
			text = expanded
		}
	}
	return expandMentionsBudget(text, deny, maxTokens)
}
