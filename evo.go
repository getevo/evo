package evo

import (
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/getevo/evo/v2/lib/application"
	"github.com/getevo/evo/v2/lib/args"
	"github.com/getevo/evo/v2/lib/log"
	"github.com/getevo/evo/v2/lib/settings"

	dbo "github.com/getevo/evo/v2/lib/db"
	"github.com/getevo/evo/v2/lib/generic"
	"github.com/getevo/evo/v2/lib/memo"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/etag"
	frecover "github.com/gofiber/fiber/v3/middleware/recover"
)

var (
	app            *fiber.App
	Any            func(request *Request) error
	setupStartTime time.Time
)
var http = HTTPConfig{}
var fiberConfig = fiber.Config{}
var Application *application.App

// Setup set up the EVO app.
// Optional params: pass a db.Driver to select the database driver (e.g. pgsql.Driver{} or mysql.Driver{}).
// Returns an error if setup fails instead of calling log.Fatal, allowing for graceful error handling.
func Setup(params ...any) error {
	setupStartTime = time.Now()
	Application = application.GetInstance()
	var err = settings.Init()
	if err != nil {
		return fmt.Errorf("failed to initialize settings: %w", err)
	}

	// Register fills every key the HTTP section leaves out with its default.
	settings.Register("HTTP", &http)
	settings.Get("HTTP").Cast(&http)

	loadMCPConfig()

	err = generic.Parse(http).Cast(&fiberConfig)

	if err != nil {
		log.Fatal("Unable to retrieve HTTP server configurations: ", err)
	}
	// Fiber v3 keeps one suffix per encoding; the setting is the gzip one.
	fiberConfig.CompressedFileSuffixes = map[string]string{
		"gzip": ".fiber.gz",
		"br":   ".fiber.br",
		"zstd": ".fiber.zst",
	}
	if http.CompressedFileSuffix != "" {
		fiberConfig.CompressedFileSuffixes["gzip"] = http.CompressedFileSuffix
	}

	// Extract driver from params
	var driverCount int
	for _, p := range params {
		if d, ok := p.(dbo.Driver); ok {
			driverCount++
			if driverCount > 1 {
				return fmt.Errorf("only one database driver can be registered")
			}
			dbo.RegisterDriver(d)
		}
	}

	app = fiber.New(fiberConfig)
	// Recovery goes first so it wraps every other middleware and handler.
	if http.Recover {
		app.Use(recoverMiddleware())
	}
	if http.ETag {
		app.Use(etag.New())
	}
	if settings.Get("Database.Enabled").Bool() {
		if dbo.GetDriver() == nil {
			return fmt.Errorf("Database.Enabled is true but no driver passed to evo.Setup()")
		}
		// Validate that config type matches the provided driver
		configType := strings.ToLower(settings.Get("Database.Type").String())
		driverName := dbo.GetDriver().Name()
		validNames := map[string]string{
			"mysql": "mysql", "mariadb": "mysql",
			"postgres": "postgres", "postgresql": "postgres", "pgsql": "postgres",
		}
		if expected, ok := validNames[configType]; ok && expected != driverName {
			return fmt.Errorf("Database.Type is '%s' but driver '%s' was provided", configType, driverName)
		}

		db = GetDBO()
		if db != nil {
			dbo.Register(db)
			if err := settings.LoadDatabaseSettings(); err != nil {
				log.Warning("Failed to load database settings: ", err)
				// Continue without database settings
			}
		} else {
			log.Warning("Database is nil, skipping database settings load")
		}
	}

	memo.Register()
	return nil
}

// Run start EVO Server
// Returns an error if the server fails to start, allowing for graceful shutdown.
func Run() error {
	Application.Run()

	//do database migrations (once: prefork children run main again)
	if args.Exists("--migration-do") && !fiber.IsChild() {

		err := dbo.DoMigration()

		if err != nil {
			log.Error("unable to perform database migrations", "error", err)
		} else {
			log.Info("database migrations performed successfully")
		}
	}

	if args.Exists("--migration-dry-run") {
		dbo.DryRunMigration()
		os.Exit(0)
	}

	if args.Exists("--migration-dump") {
		dbo.DumpSchema()
		os.Exit(0)
	}

	// Register health check endpoints
	registerHealthCheckEndpoints()

	// Register the MCP endpoint. This happens after Application.Run() so that
	// every sub-application has registered its tools, and before the catch-all
	// middleware below would swallow the route.
	registerMCPEndpoints()

	if Any != nil {
		app.Use(func(ctx fiber.Ctx) error {
			r := Upgrade(ctx)
			if err := Any(r); err != nil {
				return err
			}
			return nil
		})
	} else {
		// Last middleware to match anything
		app.Use(func(c fiber.Ctx) error {
			return c.SendStatus(404)
		})
	}

	// With prefork every child runs this code too; only the master prints.
	if !fiber.IsChild() {
		printStartupBanner()
	}

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- app.Listen(http.Host+":"+http.Port, listenConfig())
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(quit)

	select {
	case err := <-serverErr:
		if err != nil {
			return fmt.Errorf("unable to start web server: %w", err)
		}
		return nil
	case <-quit:
		fmt.Println("\nshutdown signal received. graceful shutdown in progress...")
		fmt.Println("press Ctrl+C again to force kill")

		// Listen for a second signal to force kill
		go func() {
			<-quit
			fmt.Println("\nforce kill signal received. exiting immediately.")
			os.Exit(1)
		}()

		// Run graceful shutdown with a 5-second deadline
		done := make(chan error, 1)
		go func() {
			done <- Shutdown()
		}()

		select {
		case err := <-done:
			return err
		case <-time.After(5 * time.Second):
			fmt.Println("graceful shutdown timed out after 5 seconds. forcing exit.")
			os.Exit(1)
			return nil
		}
	}
}

// recoverMiddleware turns a handler panic into a 500 and logs it with the stack.
func recoverMiddleware() fiber.Handler {
	return frecover.New(frecover.Config{
		EnableStackTrace: true,
		StackTraceHandler: func(c fiber.Ctx, e any) {
			log.Error("recovered panic", "panic", e, "method", c.Method(), "path", c.Path(), "stack", string(debug.Stack()))
		},
	})
}

// listenConfig holds the HTTP settings fiber v3 reads in Listen, not in New.
func listenConfig() fiber.ListenConfig {
	return fiber.ListenConfig{
		DisableStartupMessage: true,
		EnablePrefork:         http.Prefork,
		ListenerNetwork:       http.Network,
		EnablePrintRoutes:     http.EnablePrintRoutes,
	}
}

// GetFiber return fiber instance
func GetFiber() *fiber.App {
	return app
}

func Register(applications ...application.Application) *application.App {
	return Application.Register(applications...)
}

// printStartupBanner prints a Fiber-style startup box with server info
func printStartupBanner() {
	const boxWidth = 56
	const colWidth = 26

	// --- helpers ---

	centerLine := func(s string) string {
		if len(s) >= boxWidth {
			return s[:boxWidth]
		}
		left := (boxWidth - len(s)) / 2
		right := boxWidth - len(s) - left
		return strings.Repeat(" ", left) + s + strings.Repeat(" ", right)
	}

	dotFill := func(key, value string, width int) string {
		n := width - len(key) - len(value) - 2
		if n < 1 {
			n = 1
		}
		return key + " " + strings.Repeat(".", n) + " " + value
	}

	padRight := func(s string, width int) string {
		if len(s) >= width {
			return s[:width]
		}
		return s + strings.Repeat(" ", width-len(s))
	}

	twoCol := func(k1, v1, k2, v2 string) string {
		left := padRight(dotFill(k1, v1, colWidth), colWidth)
		right := padRight(dotFill(k2, v2, colWidth), colWidth)
		return " " + left + "  " + right + " "
	}

	// --- collect data ---

	listenAddr := fmt.Sprintf("http://%s:%s", http.Host, http.Port)

	routeCount := 0
	handlerCount := 0
	allRoutes := app.GetRoutes(false)
	handlerCount = len(allRoutes)
	endpointRoutes := app.GetRoutes(true)
	routeCount = len(endpointRoutes)

	appCount := len(Application.GetApps())
	pid := os.Getpid()
	goVer := runtime.Version()
	startup := time.Since(setupStartTime).Round(time.Millisecond).String()

	prefork := "Disabled"
	if listenConfig().EnablePrefork {
		prefork = "Enabled"
	}

	// --- build lines ---

	lines := []string{
		centerLine("EVO"),
		centerLine(listenAddr),
		centerLine(""),
		twoCol("Routes", fmt.Sprint(routeCount), "Handlers", fmt.Sprint(handlerCount)),
		twoCol("Apps", fmt.Sprint(appCount), "Prefork", prefork),
		twoCol("PID", fmt.Sprint(pid), "Startup", startup),
		twoCol("Go", goVer, "Concurrency", fmt.Sprint(http.Concurrency)),
	}

	if settings.Get("Database.Enabled").Bool() {
		dbType := settings.Get("Database.Type").String()
		dbName := settings.Get("Database.Database").String()
		lines = append(lines, twoCol("Database", dbType, "DB Name", dbName))
	}

	// --- print box ---

	fmt.Println()
	fmt.Println(" ┌" + strings.Repeat("─", boxWidth) + "┐")
	for _, line := range lines {
		fmt.Println(" │" + line + "│")
	}
	fmt.Println(" └" + strings.Repeat("─", boxWidth) + "┘")
	fmt.Println()
}
