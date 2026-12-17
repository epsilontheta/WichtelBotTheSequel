package server

import (
	// "fmt"
	"lommix/wichtelbot/server/components"
	"lommix/wichtelbot/server/store"
	"net/http"
	"strings"
)

// ----------------------------------
// create page
func (app *AppState) Create(writer http.ResponseWriter, request *http.Request) {
	path := request.URL.Path
	if path != "/" && !strings.HasPrefix(path, "/key/") {
		return
	}

	if app.Mode == Debug {
		app.Templates.Load()
		app.Snippets.Load()
	}

	lang := components.LangFromRequest(request)
	var err error
	context := components.TemplateContext{}
	context.Snippets = app.Snippets.GetList(lang)
	context.User, _ = app.CurrentUserFromSession(request)

	writer.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate") // HTTP 1.1.

	if context.IsLoggedIn() {
		http.Redirect(writer, request, "/party/", http.StatusSeeOther)
		return
	}

	app.setExpiry(&context, lang)
	err = app.Templates.Render(writer, "create.html", context)
	if err != nil {
		http.Error(writer, "Not found", http.StatusNotFound)
	}
}

// ----------------------------------
// party page: the room for its members, join and login for everyone else
func (app *AppState) Party(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if app.Mode == Debug {
		app.Templates.Load()
		app.Snippets.Load()
	}

	lang := components.LangFromRequest(request)
	context := components.TemplateContext{}
	context.Snippets = app.Snippets.GetList(lang)
	context.User, _ = app.CurrentUserFromSession(request)
	context.RoomKey = strings.TrimPrefix(request.URL.Path, "/party/")

	writer.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate") // HTTP 1.1.

	page := "party.html"
	if context.RoomKey == "" {
		if context.IsLoggedIn() && context.User.Party != nil {
			http.Redirect(writer, request, "/party/"+context.User.Party.Key, http.StatusSeeOther)
			return
		}
	} else {
		party, err := store.FindPartyByKey(context.RoomKey, app.Db)
		switch {
		case err != nil:
			context.PartyNotFound = true
		case context.IsLoggedIn() && context.User.PartyId == party.Id:
			page = "profile.html"
		case party.State == store.Played:
			context.PartyPlayed = true
		}
	}

	app.setExpiry(&context, lang)
	err := app.Templates.Render(writer, page, context)
	if err != nil {
		http.Error(writer, "Not found", http.StatusNotFound)
	}
}

// ----------------------------------
// old join and login links lead to the party page
func (app *AppState) Join(writer http.ResponseWriter, request *http.Request) {
	key := strings.TrimPrefix(request.URL.Path, "/join/")
	http.Redirect(writer, request, "/party/"+key, http.StatusMovedPermanently)
}

func (app *AppState) Login(writer http.ResponseWriter, request *http.Request) {
	switch request.Method {
	case http.MethodGet:
		key := strings.TrimPrefix(strings.TrimPrefix(request.URL.Path, "/login"), "/")
		http.Redirect(writer, request, "/party/"+key, http.StatusMovedPermanently)
	case http.MethodPost:
		Login(app, writer, request)
	default:
		http.Error(writer, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// ----------------------------------
// profile page, kept for old links
func (app *AppState) Profile(writer http.ResponseWriter, request *http.Request) {
	http.Redirect(writer, request, "/party/", http.StatusSeeOther)
}

// setExpiry tells the templates when parties are deleted, as configured.
func (app *AppState) setExpiry(context *components.TemplateContext, lang components.Language) {
	expiry := &app.Settings.ExpirySettings
	context.ExpiresAfter = app.Snippets.Duration(expiry.Longest(), lang)
	if context.User.Party != nil {
		context.ExpiresOn = app.Snippets.Date(expiry.DeletedAt(*context.User.Party), lang)
	}
}
