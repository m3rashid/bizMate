package utils

import (
	"fmt"

	"bizMate/contracts"

	"github.com/gofiber/fiber/v2"
)

type PaginationRequestQuery struct {
	Page  int32 `query:"page"`
	Limit int32 `query:"limit"`
}

type PaginationResponse[T any] struct {
	contracts.PaginationResponse[T]
}

func (pgRes *PaginationResponse[T]) ParseQuery(ctx *fiber.Ctx, maxLimit int32) error {
	reqQuery := PaginationRequestQuery{}
	if err := ctx.QueryParser(&reqQuery); err != nil {
		fmt.Println(err)
	}

	pageNo := Ternary(reqQuery.Page == 0, 1, reqQuery.Page)
	pageLimit := min(Ternary(reqQuery.Limit == 0, 10, reqQuery.Limit), maxLimit)

	pgRes.Limit = pageLimit
	pgRes.Page = pageNo
	return nil
}

func (pgRes *PaginationResponse[T]) BuildPaginationResponse() {
	pgRes.Count = len(pgRes.Docs)
	pgRes.HasNextPage = pgRes.TotalDocs > int64(pgRes.Limit*pgRes.Page)
	pgRes.HasPreviousPage = pgRes.Page > 1
	if pgRes.Docs == nil {
		pgRes.Docs = []T{}
	}
}
