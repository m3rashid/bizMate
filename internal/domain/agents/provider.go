package agents

import (
	"errors"
	"strings"

	agentruntime "bizMate/internal/domain/agents/runtime"
	envpkg "bizMate/internal/platform/env"
)

func newProvider() (agentruntime.Provider, string, error) {
	model := strings.TrimSpace(envpkg.Env.AgentModel)
	if model == "" {
		return nil, "", errors.New("agent model is not configured")
	}

	switch envpkg.Env.AgentModelProvider {
	case "anthropic":
		if envpkg.Env.AgentApiKey == "" {
			return nil, "", errors.New("agent api key is not configured")
		}
		return agentruntime.NewAnthropic(envpkg.Env.AgentApiKey), model, nil
	default:
		return agentruntime.NewOpenAICompatible(envpkg.Env.AgentBaseUrl, envpkg.Env.AgentApiKey), model, nil
	}
}
