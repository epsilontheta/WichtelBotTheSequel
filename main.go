package main

import (
	"database/sql"
	"fmt"
	"lommix/wichtelbot/server"
	"lommix/wichtelbot/server/admin"
	"lommix/wichtelbot/server/components"
	"lommix/wichtelbot/server/store"
	"net/http"
	"os"
	"strconv"

	_ "github.com/mattn/go-sqlite3"
)

func main() {
	if len(os.Args) < 2 {
		fail("Please provide a command: 'init' 'dev' 'prod' 'admin'")
	}
	command := os.Args[1]

	const dbPath = "db/wichtel.db"
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		fail("Failed to open DB Connection: ", err)
	}

	// existing databases get new columns without a manual `init`
	if command == "dev" || command == "prod" {
		if err := store.SchemaUp(db); err != nil {
			fail("Failed to update schema: ", err)
		}
	}

	switch command {
	// -------------------------------------
	// database commands
	// -------------------------------------
	case "init":
		if err := store.SchemaUp(db); err != nil {
			fail("Failed to create schema: ", err)
		}
	// -------------------------------------
	// admin cli, see `wichtelbot admin help`
	// -------------------------------------
	case "admin":
		components.LoadEnv()
		settings, err := components.LoadSettingsFromEnv()
		if err != nil {
			fail("Failed to load settings: ", err)
		}
		env := &admin.Env{Db: db, DbPath: dbPath, Settings: settings, In: os.Stdin, Out: os.Stdout}
		if err := admin.Run(env, os.Args[2:]); err != nil {
			fail("error:", err)
		}
	// -------------------------------------
	// start dev server
	// -------------------------------------
	case "dev":
		app := newApp(db, server.Debug)

		println("starting listening on 3000")
		app.RegisterHandler()
		http.ListenAndServe(":3000", nil)
	// -------------------------------------
	// start production server
	// -------------------------------------
	case "prod":
		app := newApp(db, server.Prod)
		settings := app.Settings

		if settings.Https != nil {
			println("starting http redirect")
			go http.ListenAndServe(":"+strconv.Itoa(settings.Http.Port), http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				http.Redirect(writer, request, "https://"+request.Host, http.StatusMovedPermanently)
			}))

			println("starting https")
			app.RegisterHandler()
			err := http.ListenAndServeTLS(":"+strconv.Itoa(settings.Https.Port), settings.Https.SslCertPath, settings.Https.SslKeyPath, nil)
			if err != nil {
				fmt.Println(err)
			}
		} else {
			println("starting http")
			app.RegisterHandler()
			err := http.ListenAndServe(":"+strconv.Itoa(settings.Http.Port), nil)
			if err != nil {
				fmt.Println(err)
			}
		}
	default:
		fail("Invalid command\nOptions are\n'init' 'dev' 'prod' 'admin' ")
	}
}

// newApp loads templates, snippets and settings and starts the cleanup routine.
func newApp(db *sql.DB, mode server.RunState) *server.AppState {
	tmpl := &components.Templates{}
	if err := tmpl.Load(); err != nil {
		fail("Failed to load Templates: ", err)
	}

	snippets := &components.Snippets{}
	if err := snippets.Load(); err != nil {
		fail("Failed to load Snippets: ", err)
	}

	components.LoadEnv()
	settings, err := components.LoadSettingsFromEnv()
	if err != nil {
		fail("Failed to load settings: ", err)
	}

	app := &server.AppState{
		Db:        db,
		Templates: tmpl,
		Mode:      mode,
		Snippets:  snippets,
		Settings:  settings,
		Sessions:  &components.CookieJar{Db: db},
	}

	println("starting cleaner")
	go app.CleanupRoutine()

	return app
}

func fail(msg ...any) {
	fmt.Fprintln(os.Stderr, msg...)
	os.Exit(1)
}
