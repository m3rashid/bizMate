package export

import (
	"bizMate/utils"
	"fmt"

	"github.com/gofiber/fiber/v2"
)

func getFileName(tableName string, ctx *fiber.Ctx) string {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	return fmt.Sprintf("%s-%d_%d-records", tableName, userId, workspaceId)
}
