package config

import (
	"errors"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	DBDSN      string
	BcryptCost int
	Addr       string
}

func Load() (Config, error) {
	cfg := Config{
		DBDSN:      strings.TrimSpace(os.Getenv("DB_DSN")),
		BcryptCost: 12,
		Addr:       strings.TrimSpace(os.Getenv("APP_ADDR")),
	}

	if cfg.DBDSN == "" {
		return Config{}, errors.New("DB_DSN is required")
	}

	if cfg.Addr == "" {
		cfg.Addr = ":8080"
	}

	if raw := strings.TrimSpace(os.Getenv("BCRYPT_COST")); raw != "" {
		cost, err := strconv.Atoi(raw)
		if err != nil || cost < 10 || cost > 14 {
			return Config{}, errors.New(
				"BCRYPT_COST must be an integer from 10 to 14",
			)
		}
		cfg.BcryptCost = cost
	}

	return cfg, nil
}
