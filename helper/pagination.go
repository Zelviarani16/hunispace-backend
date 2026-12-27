package helper

import (
	"strconv"

	"github.com/gofiber/fiber/v2"

	"hunispace/app/model"
)

func ParsePage(c *fiber.Ctx) (model.PageQuery, error) {
	p := model.PageQuery{Page: 1, PerPage: model.DefaultPerPage}
	if v := c.Query("page"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return p, BadRequest("page harus bilangan bulat mulai dari 1")
		}
		p.Page = n
	}
	if v := c.Query("per_page"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > model.MaxPerPage {
			return p, BadRequest("per_page harus bilangan bulat 1 sampai 100")
		}
		p.PerPage = n
	}
	return p, nil
}

func SuccessPaged(c *fiber.Ctx, status int, message string, data any, meta model.PageMeta) error {
	return c.Status(status).JSON(model.WebResponse{Success: true, Message: message, Data: data, Meta: &meta})
}