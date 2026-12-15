package contracts

// AuthorizeDecision is the consent page's answer to an authorization request.
type AuthorizeDecision struct {
	ClientID            string   `json:"client_id"`
	RedirectURI         string   `json:"redirect_uri"`
	ResponseType        string   `json:"response_type"`
	Scope               string   `json:"scope"`
	State               string   `json:"state"`
	CodeChallenge       string   `json:"code_challenge"`
	CodeChallengeMethod string   `json:"code_challenge_method"`
	Resource            string   `json:"resource"`
	WorkspaceID         string   `json:"workspace_id"`
	Decision            string   `json:"decision"`
	GrantedScopes       []string `json:"granted_scopes"`
}

// RegisterClientReqBody registers a dynamic OAuth client.
type RegisterClientReqBody struct {
	ClientName   string   `json:"client_name"`
	RedirectURIs []string `json:"redirect_uris"`
}
