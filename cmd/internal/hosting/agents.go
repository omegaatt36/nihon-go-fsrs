package hosting

import (
	"fmt"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/omegaatt36/nihon-go-fsrs/core/accesstoken"
	"github.com/omegaatt36/nihon-go-fsrs/core/oauth"
	"github.com/omegaatt36/nihon-go-fsrs/core/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/core/webapp"
)

func (c *Config) AgentFlags() []cli.Flag {
	return []cli.Flag{
		&cli.BoolFlag{
			Name:        "mcp-enabled",
			Sources:     cli.EnvVars("MCP_ENABLED"),
			Destination: &c.MCPEnabled,
			Usage:       "let signed-in learners connect AI assistants that read their progress, read-only",
		},
		&cli.StringFlag{
			Name:        "mcp-oauth-client-hosts",
			Sources:     cli.EnvVars("MCP_OAUTH_CLIENT_HOSTS"),
			Destination: &c.OAuthClientHosts,
			Value:       strings.Join(webapp.DefaultOAuthClientHosts, ","),
			Usage:       "comma-separated hosts whose AI apps may sign in with OAuth, matched against the host of the app's client ID URL; * allows any",
		},
	}
}

func (c *Config) OAuthHosts() []string {
	return strings.Split(c.OAuthClientHosts, ",")
}

func (c *Config) AgentAccess(store *sqlite.Store) (*accesstoken.Service, *oauth.Service, error) {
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
