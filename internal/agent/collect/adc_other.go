//go:build !windows && !linux && !freebsd

package collect

import (
	"context"

	"github.com/boonkerz/roster/internal/shared"
)

func isDomainControllerOS() bool                        { return false }
func domainControllerOS(context.Context) *shared.DCInfo { return nil }
