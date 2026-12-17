package commands

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/schedule"
)

var All = []laravel.Command{}

func Schedule(ctx context.Context, s *schedule.Schedule) {}
