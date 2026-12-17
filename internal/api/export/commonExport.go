package export

import (
	"fmt"
	"net/http"

	"bizMate/internal/platform/authn"
)

func getFileName(tableName string, r *http.Request) string {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	return fmt.Sprintf("%s-%d_%d-records", tableName, userId, workspaceId)
}
