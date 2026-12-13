package browser

import (
	"context"

	"github.com/AdguardTeam/urlfilter/rules"
	"github.com/maoshultz-droid/ab-chrome/internal/config"
	"github.com/maoshultz-droid/ab-chrome/internal/desktop"
)

func Managed(ctx context.Context, cfg config.Settings, control *desktop.Controller) error {
	dirs, err := config.Locations()
	if err != nil {
		return err
	}
	return launch(ctx, cfg, dirs, false, &controlledFilters{Controller: control})
}

type controlledFilters struct {
	filters
	*desktop.Controller
}

func (m *controlledFilters) Blocked(url, source string, k rules.RequestType) bool {
	return !m.Paused() && m.filters.Blocked(url, source, k)
}
func (m *controlledFilters) Styles(url string) string {
	if m.Paused() {
		return ""
	}
	return m.filters.Styles(url)
}
