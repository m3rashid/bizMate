package export

import (
	"fmt"
	"net/http"

	"bizMate/utils"
)

func getFileName(tableName string, r *http.Request) string {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	return fmt.Sprintf("%s-%d_%d-records", tableName, userId, workspaceId)
}
