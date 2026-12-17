# The Soppo dialect in this Go fork

This is a native Go compiler extension inspired by Soppo, not the upstream
Soppo transpiler. Regular Go semantics apply except where this guide describes
an extension. There is no separate runtime or generated `.go` source step.

## Source modes

The compiler selects a mode per file. `.go` files use standard Go syntax;
`.sop` files enable this dialect. A package may contain both, and either kind
of file can call into the other. `enum`, `match`, and `guard` are keywords only
in `.sop` files.

Build the fork with `(cd src && ./make.bash)`, then use its `bin/go`. Its
`go build`, `go run`, and `go list` discover `.sop` files alongside `.go` files.
Try the examples from the toolchain checkout:

```sh
./bin/go run test/soppo_guard.sop
./bin/go run test/soppo_try.sop
./bin/go run test/soppo_enum.sop
```

## Guards for `(value, bool)`

```sop
guard value := body(w, r) else { return }
process(value)
```

The right-hand side is evaluated once. Its last result must be `bool` (or an
alias), and there must be at least one preceding result. Those results are
bound only on success. A guard also accepts Go's comma-ok map lookup, type
assertion, and channel receive:

```sop
guard item := items[id] else { return ErrNotFound }
guard text := item.(string) else { return ErrWrongType }
```

The targets use ordinary Go `:=` rules: bind each result before the final
`bool`, use `_` to discard individual results, and introduce at least one new
variable.
New names are in scope after the `else` block, not inside it. Any existing
target that is redeclared keeps its old value on failure.

The `else` block must not fall through. An explicit `return`, a `break` or
`continue` that leaves the block, or the predeclared `panic` can satisfy this
rule. Loops, branches, and `goto` are still checked under Go's normal control
flow and declaration-scope rules. `guard` is a statement, not an expression or
control-statement initializer. Write `else` before a newline that would insert
an implicit semicolon.

Unlike Swift's `guard let`, this construct checks a Go success flag, not an
optional. Use postfix `?` for results ending in `error` instead.

## Error propagation

```go
func configure(path string) (int, error) {
	port := readPort(path) ? // readPort returns (int, error)
	validate(port) ?        // validate returns error
	return port, nil
}
```

`?` follows a function or method call, which runs once. Without a handler, a
non-nil error causes the enclosing function to return that error and the zero
values for its other results. The
function's last result must be the predeclared `error` type or an alias of it.
Named results and deferred calls behave as with an explicit return.

Use `?` as the entire right-hand side of `:=` or `=` to keep every result
before the trailing `error`. For example, if `loadConfig` returns
`(string, int, error)`:

```go
host, port := loadConfig() ?
```

The number of targets must match the number of non-error results. Use `_` to
ignore individual values, or `loadConfig() ?` as a standalone statement to
ignore all of them. Without a handler, assignment targets are evaluated and
assigned only on success. These forms work in statement lists, not in
expressions or control statement headers.

### Custom handlers

```go
port := readPort(path) ? err {
	return 0, fmt.Errorf("reading port: %w", err)
}
```

The handler runs only on a non-nil error. The name is optional (`? { ... }`),
and its scope is the handler block. With a custom handler, non-error results
are assigned before the block runs, so they are available inside the handler.
There is no implicit return; if the block falls through, execution continues after it.
The enclosing function need not return an error when a handler is supplied.

## Named arguments

```go
func createUser(name string, age int, active bool) User { /* ... */ }

createUser(active: true, name: "alice", age: 30)
createUser("alice", active: true, age: 30)
```

Named arguments reserve their parameter slots; positional arguments fill the
remaining slots from left to right. Arguments are evaluated in parameter order.
Positional arguments cannot follow named arguments except in variadic calls.
The variadic parameter itself cannot be named. Built-ins and conversions do not
accept named arguments, and all required parameters still need an argument.

## Unit enums and exhaustive match

```go
type Color enum {
	Red
	Green
	Blue
}

func action(c Color) string {
	match c {
	case Color.Red, Color.Blue:
		return "stop"
	case Color.Green:
		return "go"
	}
}
```

A unit variant has no payload. `Color.Green` is a `Color` value, and the zero
value is the first declared variant (`Color.Red` above). Enum values can be
compared and used as map keys. `.go` files can pass and compare enum values
without gaining the new syntax.

`match` evaluates its subject once and executes one arm. Cases must name
variants of the subject's enum. Every variant must be covered or there must be
a `default` arm. Duplicate cases and `fallthrough` are errors. Lowercase
variant names are package-private and still count toward exhaustiveness;
match them from outside the package with a `default` arm.

This dialect does not yet support enum payloads, destructuring, string-backed
or generic enum declarations, or matching non-enum values.

## Attributes

Bracketed attributes can precede package-level functions, methods, and types,
as well as fields and enum variants of package-level types. Stack multiple
attributes on the same target to register them in source order.

```sop
package api

import attrs "github.com/halcyonnouveau/soppo/runtime"

type Route struct { Path string }
type Column struct { Name string }

type User struct {
    [Column{Name: "user_id"}]
    ID int
}

[Route{Path: "/users"}]
[MustUse]
func ListUsers() []User { return nil }

func UsersRoute() (Route, bool) {
    return attrs.GetAttr[Route]("api.ListUsers", "")
}
```

A typed attribute is a Go struct literal, checked in the file's package scope.
`[Route]` is shorthand for `[Route{}]`. Each file with typed attributes must
explicitly import `github.com/halcyonnouveau/soppo/runtime` by name or alias
(not as `.` or `_`). Add that module with this toolchain's `go get`.
The compiler registers the values through `RegisterAttr` during package
initialization. Query them after the declaring package has initialized.

Runtime keys follow the upstream API: `("api.ListUsers", "")` for a function,
`("api.User.Load", "")` for a method, `("api.User", "")` for a type, and
`("api.User", "ID")` for a field. Enum variants use the enum's target and
variant name as the second key. These keys use the package clause name, not
the import path.

`[MustUse]` is built in and needs no runtime import. It requires a function
or method with results. A Soppo caller may not discard the result of a
statically identified call as a bare statement, including in `go` and `defer`
statements. The check works across imports, does not track function values,
and does not apply to `.go` callers. An explicit assignment to `_` is allowed.
`[Deprecated]` has no special treatment in this dialect.

## Tooling limits

`go test` discovers tests, benchmarks, fuzz targets, and example functions in
both `_test.go` and `_test.sop`. The standard `go/parser`, `gofmt`, `go vet`, and
coverage instrumentation do not understand these extensions, so run
`go test -vet=off` without coverage for packages using `.sop`. Keep cgo
declarations in `.go` files. This is a subset of Soppo: nil safety,
immutability, and interpolation are not implemented here.
