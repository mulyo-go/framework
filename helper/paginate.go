package helper

import (
	"gorm.io/gorm"
)

// Paginator holds paginated query results and metadata.
type Paginator[T any] struct {
	Data        []T   `json:"data"`
	Total       int64 `json:"total"`
	PerPage     int   `json:"per_page"`
	CurrentPage int   `json:"current_page"`
	LastPage    int   `json:"last_page"`
	From        int   `json:"from"`
	To          int   `json:"to"`
	HasMore     bool  `json:"has_more"`
}

// Paginate executes a count and offset/limit query on a GORM DB scope.
func Paginate[T any](db *gorm.DB, page, perPage int) (*Paginator[T], error) {
	if page < 1 {
		page = 1
	}
	if perPage <= 0 {
		perPage = 15
	}

	var total int64
	if err := db.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, err
	}

	lastPage := int((total + int64(perPage) - 1) / int64(perPage))
	if lastPage < 1 {
		lastPage = 1
	}

	offset := (page - 1) * perPage
	var items []T
	if err := db.Session(&gorm.Session{}).Offset(offset).Limit(perPage).Find(&items).Error; err != nil {
		return nil, err
	}
	if items == nil {
		items = []T{}
	}

	from := 0
	to := 0
	if len(items) > 0 {
		from = offset + 1
		to = offset + len(items)
	}

	return &Paginator[T]{
		Data:        items,
		Total:       total,
		PerPage:     perPage,
		CurrentPage: page,
		LastPage:    lastPage,
		From:        from,
		To:          to,
		HasMore:     page < lastPage,
	}, nil
}
