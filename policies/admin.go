package policies

import (
	"context"

	"go.laravel.com/auth"

	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/services"
)

// ViewObservability authorizes access to the OpenTelemetry & structured observability admin view.
// When DUCKLENS_ADMIN_EMAILS is unset, any authenticated workspace user may inspect telemetry
// (ideal for local single-user setups). When set to a comma-separated list of emails (in .env or
// process environment), only listed administrators are allowed.
func ViewObservability() auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		if services.From(ctx).Security.IsAdmin(user.Email) {
			return nil
		}
		return auth.Deny("Administrator access is required to view observability telemetry.")
	}
}
