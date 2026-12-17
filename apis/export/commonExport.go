package export

import (
	"fmt"
	"net/http"

	"bizMate/authn"
)

func getFileName(tableName string, r *http.Request) string {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	return fmt.Sprintf("%s-%d_%d-records", tableName, userId, workspaceId)
}
