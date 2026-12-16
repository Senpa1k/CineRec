package services

// Services composes the application services used by HTTP handlers.
type Services struct {
	*MovieService
	*UserService
}

func NewServices(movies MovieRepository, users UserRepository, tokenIssuer TokenIssuer) (*Services, error) {
	userService, err := NewUserService(users, tokenIssuer)
	if err != nil {
		return nil, err
	}
	return &Services{MovieService: NewMovieService(movies), UserService: userService}, nil
}
