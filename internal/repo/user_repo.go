package repo

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"example.com/pz9-auth/internal/core"
)

var (
	ErrUserNotFound = errors.New("user not found")
	ErrEmailTaken   = errors.New("email already in use")
)

type UserRepo struct {
	db *gorm.DB
}

func NewUserRepo(database *gorm.DB) *UserRepo {
	return &UserRepo{db: database}
}

func (r *UserRepo) AutoMigrate(ctx context.Context) error {
	return r.db.WithContext(ctx).AutoMigrate(&core.User{})
}

func (r *UserRepo) Create(ctx context.Context, user *core.User) error {
	err := r.db.WithContext(ctx).Create(user).Error

	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrEmailTaken
	}

	return err
}

func (r *UserRepo) ByEmail(
	ctx context.Context,
	email string,
) (core.User, error) {
	var user core.User

	err := r.db.WithContext(ctx).
		Where("email = ?", email).
		First(&user).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return core.User{}, ErrUserNotFound
	}
	if err != nil {
		return core.User{}, err
	}

	return user, nil
}
