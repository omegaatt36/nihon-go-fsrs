package hosting

import (
	"fmt"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/accesstoken"
	"github.com/omegaatt36/nihon-go-fsrs/core/oauth"
	"github.com/omegaatt36/nihon-go-fsrs/core/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/core/webapp"
)

func (c *Config) oauthHosts() []string {
	return strings.Split(c.OAuthClientHosts, ",")
}

func (c *Config) agentAccess(store *sqlite.Store) (*accesstoken.Service, *oauth.Service, error) {
	if !c.MCPEnabled {
		return nil, nil, nil
	}
	tokens, err := accesstoken.New(store)
	if err != nil {
		return nil, nil, fmt.Errorf("set up access tokens: %w", err)
	}
	if c.PublicURL == "" {
		return tokens, nil, nil
	}
	resource, err := webapp.MCPResource(c.PublicURL)
	if err != nil {
		return nil, nil, fmt.Errorf("check PUBLIC_URL: %w", err)
	}
	grants, err := oauth.New(store, tokens, resource, webapp.AgentScopes)
	if err != nil {
		return nil, nil, fmt.Errorf("set up oauth: %w", err)
	}
	return tokens, grants, nil
}
