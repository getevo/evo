# EVO Framework

EVO is a Go framework for building backend services. It gives you a web server, settings, a database layer with migrations, logging, caching, messaging and many small helpers, all under one import path.

You split your code into small apps. Each app registers its own routes, models and settings. EVO wires them together and starts the server.

```go
package main

import "github.com/getevo/evo/v2"

func main() {
    if err := evo.Setup(); err != nil {
        panic(err)
    }
    evo.Get("/hello", func(r *evo.Request) any {
        return "hello world"
    })
    if err := evo.Run(); err != nil {
        panic(err)
    }
}
```

Run it and open `http://localhost:8080/hello`. You get `{"success":true,"data":"hello world"}`.

## Table of Contents
- [Getting Started](#getting-started)
- [Configuration and Settings](docs/configuration.md)
- [Web Server](docs/webserver.md)
- [HTTP Responses (Outcome)](docs/outcome.md)
- [Database](docs/database.md)
  - [MySQL Driver](docs/mysql.md)
  - [PostgreSQL Driver](docs/pgsql.md)
  - [SQLite Driver](docs/sqlite.md)
  - [Database Migration](docs/migration.md)
  - [Vector Columns (pgvector)](docs/vector.md)
- [Health Checks](docs/health-checks.md)
- [MCP Server (AI agent tools)](docs/mcp.md)
- [Shutdown Hooks](lib/shutdown/README.md)
- [Storage Interface](lib/storage/README.md)
  - [Local Filesystem](lib/storage/filesystem/README.md)
  - [S3](lib/storage/s3/README.md)
  - [SFTP](lib/storage/sftp/README.md)
  - [FTP](lib/storage/ftp/README.md)
- [Cache Interface](lib/memo/README.md)
- [Messaging Bus Interface](lib/pubsub/README.md)
- [Connectors](lib/connectors/README.md)
  - [Kafka](lib/connectors/kafka/README.md)
  - [NATS](lib/connectors/nats/README.md)
  - [Redis](lib/connectors/redis/README.md)
- [Date](lib/date/README.md)
- [Internationalization](lib/text/README.md)
- [TPL Templates](docs/tpl.md)
- [CURL](docs/curl.md)
- [Build](lib/build/README.md)
- [Args](docs/args.md)
- [Logging](docs/log.md)
  - [File Logger](docs/file_logger.md)
- [Concurrency Patterns](lib/async/README.md)
- [STract configuration language](lib/stract/README.md)
- [Local Files](lib/gpath/README.md)
- [Dot Notation](docs/dot.md)
- [Reflections](docs/reflections.md)
- [Validations](docs/validation.md)
- [GORM based pagination](https://github.com/getevo/pagination)
- [Libraries](#libraries)

## Libraries
Every package in the `lib` folder:

- [Application](lib/application/README.md) - App registration and startup order
- [Args](lib/args/README.md) - Command-line arguments
- [Async](lib/async/README.md) - Run work in parallel
- [Build](lib/build/README.md) - Build info
- [Connectors](lib/connectors/README.md) - Kafka, NATS and Redis clients
- [Curl](lib/curl/README.md) - HTTP client
- [Date](lib/date/README.md) - Dates and times
- [DB](lib/db/README.md) - Database access
- [Dot](lib/dot/README.md) - Read and write nested data with dot paths
- [Errors](lib/errors/README.md) - HTTP errors
- [Frm](lib/frm/README.md) - Error codes
- [Generic](lib/generic/README.md) - Convert any value to any type
- [Gpath](lib/gpath/README.md) - Files and paths
- [Is](lib/is/README.md) - Value checks
- [JSON](lib/json/README.md) - JSON helpers
- [Log](lib/log/README.md) - Logging
- [MCP](lib/mcp/README.md) - Model Context Protocol types and schema
- [Memo](lib/memo/README.md) - Cache
- [Outcome](lib/outcome/README.md) - HTTP responses
- [Panics](lib/panics/README.md) - Panic handling
- [Ptr](lib/ptr/README.md) - Pointer helpers
- [Pubsub](lib/pubsub/README.md) - Publish and subscribe
- [Reflections](lib/reflections/README.md) - Reflection helpers
- [Scheduler](lib/scheduler/README.md) - Run tasks on a schedule
- [Serializer](lib/serializer/README.md) - Serialize data
- [Settings](lib/settings/README.md) - Configuration
- [Shutdown](lib/shutdown/README.md) - Run cleanup when the app stops
- [SQLite](lib/sqlite/README.md) - SQLite driver
- [Storage](lib/storage/README.md) - File storage
- [Stract](lib/stract/README.md) - STract config language
- [Text](lib/text/README.md) - Text helpers
- [Tpl](lib/tpl/README.md) - Templates
- [Try](lib/try/README.md) - Try and catch
- [Validation](lib/validation/README.md) - Data validation
- [Version](lib/version/README.md) - Version compare

## Getting Started

1. Add EVO to your module:

   ```shell
   go get github.com/getevo/evo/v2
   ```

2. Write `main.go` like the example at the top. That's enough to start a server.

3. Add a `config.yml` when you need one. It's optional. Without it, the server uses the default HTTP settings and listens on `0.0.0.0:8080`.

   Here's a config with a database and the full `HTTP` section. It turns the database on, so you also need step 4:

   ```yaml
   # config.yml
   Database:
     Enabled: true
     Type: mysql
     Server: 127.0.0.1:3306
     Username: root
     Password: password
     Database: mydb
     Debug: 3
     MaxOpenConns: 100
     MaxIdleConns: 10
     ConnMaxLifTime: 1h
     SlowQueryThreshold: 500ms
   HTTP:
     Host: 0.0.0.0
     Port: "8080"
     Network: tcp4
     Prefork: false
     ServerHeader: EVO NG
     StrictRouting: false
     CaseSensitive: false
     Immutable: false
     UnescapePath: false
     ETag: false
     BodyLimit: 128kb
     Concurrency: 1024
     ReadTimeout: 1s
     WriteTimeout: 5s
     IdleTimeout: 0
     ReadBufferSize: 8kb
     WriteBufferSize: 4kb
     CompressedFileSuffix: .evo.gz
     ProxyHeader: ""
     GETOnly: false
     DisableKeepalive: false
     DisableDefaultDate: false
     DisableDefaultContentType: false
     DisableHeaderNormalizing: false
     ReduceMemoryUsage: false
     EnablePrintRoutes: false
     Recover: true
   ```

   If you write an `HTTP` section, write all of it. Keys you leave out stay empty, they don't take the defaults. Only `Recover` stays on when it's missing. See [Configuration](docs/configuration.md#the-http-section).

   `ProxyHeader` is empty on purpose. `Request.IP()` already checks the common proxy headers (`CF-Connecting-IP`, `X-Real-IP`, `X-Forwarded-For` and others). Set it only if your proxy uses a different header.

   `Recover: true` means a panic in a handler returns `500` and the server keeps running.

4. To use a database, pass its driver to `evo.Setup`:

   **MySQL:**
   ```go
   package main

   import (
       "github.com/getevo/evo/v2"
       "github.com/getevo/evo/v2/lib/mysql"
   )

   func main() {
       if err := evo.Setup(mysql.Driver{}); err != nil {
           panic(err)
       }
       if err := evo.Run(); err != nil {
           panic(err)
       }
   }
   ```

   **PostgreSQL:** import `github.com/getevo/evo/v2/lib/pgsql` and call `evo.Setup(pgsql.Driver{})`.

   **SQLite:** import `github.com/getevo/evo/v2/lib/sqlite` and call `evo.Setup(sqlite.Driver{})`.

   `Database.Type` in your config must match the driver you pass.
