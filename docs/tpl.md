# Template Library

The tpl library provides a simple yet powerful template rendering system for string interpolation. It allows you to replace variables in a template string with values from various data structures, supporting dot notation for accessing nested fields and array indexing.

## Installation

To use this package, import it in your Go code:

```go
import "github.com/getevo/evo/v2/lib/tpl"
```

## Features

- **Simple Variable Substitution**: Replace `$variable` placeholders with actual values
- **Dot Notation**: Access nested fields with `$object.field` syntax
- **Array Indexing**: Access array elements with `$array[index]` syntax
- **Nested Structures**: Support for complex nested objects and arrays
- **Type Conversion**: Automatic conversion of values to strings
- **Multiple Data Sources**: Pass multiple objects as data sources

## Function: Render

The **`Render`** function replaces placeholders in the source string with values from the provided parameters. Placeholders are identified using the following regular expression: (?mi)\$([a-z\.\_\[\]0-9]+)*.

Parameters:
- **`src`** (string): The source string containing placeholders to replace.
- **`params`** (variadic interface{}): Parameters used to replace the placeholders. Can be any type of value.

Return Value:
- **`string`**: The modified source string with placeholders replaced by corresponding parameter values.

## Usage Examples

### Basic Usage

```go
package main

import (
    "fmt"
    "github.com/getevo/evo/v2/lib/tpl"
)

func main() {
    // Simple template with variables
    template := "Hello, $name! Welcome to $app."
    
    // Render the template with a map of values
    result := tpl.Render(template, map[string]interface{}{
        "name": "John",
        "app":  "EVO Framework",
    })
    
    fmt.Println(result) // Output: Hello, John! Welcome to EVO Framework.
}
```

### Using Structs and Nested Fields

```go
package main

import (
    "fmt"
    "github.com/getevo/evo/v2/lib/tpl"
)

type User struct {
    FirstName string
    LastName  string
    Email     string
}

type App struct {
    Name    string
    Version string
}

func main() {
    // Template with dot notation for accessing struct fields
    template := "User: $user.FirstName $user.LastName ($user.Email)\nApp: $app.Name v$app.Version"
    
    // Create data structures
    user := User{
        FirstName: "Jane",
        LastName:  "Doe",
        Email:     "jane@example.com",
    }
    
    app := App{
        Name:    "EVO Framework",
        Version: "2.0.0",
    }
    
    // Render the template with multiple data sources
    result := tpl.Render(template, user, app)
    
    fmt.Println(result)
    // Output:
    // User: Jane Doe (jane@example.com)
    // App: EVO Framework v2.0.0
}
```

### Working with Arrays and Complex Structures

```go
package main

import (
    "fmt"
    "github.com/getevo/evo/v2/lib/tpl"
)

type User struct {
    Name   string
    Family string
}

func main() {
    var text = `Hello $title $user.Name $user.Family you have $sender[0] email From $sender[2][from]($sender[2][user].Name $sender[2][user].Family) at $date[0]:$date[1]:$date[2]`
    fmt.Println(tpl.Render(text, map[string]interface{}{
        "title":  "Mrs",
        "user":   User{Name: "Maria", Family: "Rossy"},
        "sender": []interface{}{1, "empty!", map[string]interface{}{"from": "example@example.com", "user": User{Name: "Marco", Family: "Pollo"}}},
        "date":   []int{10, 15, 20},
    }))
}
```

## How It Works

The tpl library uses a regular expression to find variables in the template string and replaces them with values from the provided data sources. The variable syntax is:

- Simple variable: `$variable`
- Nested field: `$object.field`
- Array element: `$array[index]`
- Combination: `$array[index].field` or `$object.array[index]`

When rendering a template, the library:

1. Searches for variables in the template using a regular expression
2. For each variable, it looks for a matching value in the provided data sources
3. If a match is found, it converts the value to a string and replaces the variable
4. If no match is found, it leaves the variable unchanged

The library supports multiple data sources, checking each one in order until it finds a match for a variable. This allows you to combine data from different sources in a single template.

---
#### [< Table of Contents](https://github.com/getevo/evo#table-of-contents)