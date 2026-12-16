package models

type Movie struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	Year  int    `json:"year"`
}

type MovieFilter struct {
	Year    int
	Query   string
	Limit   int
	Page    int
	MinYear int
	MaxYear int
	Sort    string
	Order   string
}
