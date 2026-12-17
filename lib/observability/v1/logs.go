package observability

import (
	"fmt"
	"os"
	"time"

	"github.com/rs/zerolog"
)

func setupLogger(format string) (zerolog.Logger, error) {
	zerolog.DurationFieldUnit = time.Second
	if format == "json" {
		return zerolog.New(os.Stdout).With().Timestamp().Logger(), nil
	}
	if format == "logfmt" {
		return zerolog.New(zerolog.ConsoleWriter{
			Out: os.Stdout,
		}).With().Timestamp().Logger(), nil
	}
	return zerolog.New(os.Stdout), fmt.Errorf("unsupported log format")
}
