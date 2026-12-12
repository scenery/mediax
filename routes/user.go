package routes

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/scenery/mediax/handlers"
)

func handleUser(w http.ResponseWriter, r *http.Request) {
	year := strings.TrimSpace(r.URL.Query().Get("year"))
	data, err := handlers.GetUserDashboard(year)
	if err != nil {
		handleError(w, fmt.Sprintf("failed to load user profile: %v", err), "home", http.StatusInternalServerError)
		return
	}
	renderPage(w, "user.html", data)
}
