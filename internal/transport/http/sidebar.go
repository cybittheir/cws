package http

import (
	"context"

	"corporate-workspace/internal/domain"
)

// SidebarWidget is a small block under the navigation. A widget without
// items must not be added: the sidebar shows exactly what sidebarWidgets returns.
type SidebarWidget struct {
	Title string
	Items []string
}

// sidebarWidgets collects the widgets that have something to show.
// Add a new widget as one more block that appends only when it has data.
func (h *Handler) sidebarWidgets(_ context.Context, _ domain.SessionContext) []SidebarWidget {
	var widgets []SidebarWidget

	return widgets
}
