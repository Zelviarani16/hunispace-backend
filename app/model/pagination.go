package model

const (
	DefaultPerPage = 20
	MaxPerPage     = 100
)

type PageQuery struct {
	Page    int
	PerPage int
}

func (p PageQuery) Offset() int { return (p.Page - 1) * p.PerPage }

type PageMeta struct {
	Page		int		`json:"page" example:"1"`
	PerPage		int		`json:"per_page" example:"20"`
	Total		int64	`json:"total" example:"57"`
	TotalPages	int		`json:"total_pages" example:"3"`
}

func NewPageMeta(p PageQuery, total int64) PageMeta {
	pages := int((total + int64(p.PerPage) - 1) / int64(p.PerPage))
	return PageMeta{
		Page:       p.Page,
		PerPage:    p.PerPage,
		Total:      total,
		TotalPages: pages,
	}
}

func Paginate[T any](items []T, p PageQuery) ([]T, PageMeta) {
	total := len(items)
	start := p.Offset()
	if start > total {
		start = total
	}
	end := start + p.PerPage
	if end > total {
		end = total
	}
	out := make([]T, end-start)
	copy(out, items[start:end])
	return out, NewPageMeta(p, int64(total))
}