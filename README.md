# gogenzod

[![Go Version](https://img.shields.io/badge/Go-1.26%2B-blue)](https://go.dev/)
[![Test Status](https://github.com/alex-cos/gogenzod/actions/workflows/test.yml/badge.svg)](https://github.com/alex-cos/gogenzod/actions/workflows/test.yml)
[![Codecov](https://codecov.io/gh/alex-cos/gogenzod/branch/main/graph/badge.svg)](https://codecov.io/gh/alex-cos/gogenzod)
[![Lint Status](https://github.com/alex-cos/gogenzod/actions/workflows/lint.yml/badge.svg)](https://github.com/alex-cos/gogenzod/actions/workflows/lint.yml)
[![License](https://img.shields.io/badge/License-MIT-green)](LICENSE)

`gogenzod` generates [Zod 4](https://zod.dev) schemas in TypeScript from the `struct` types of a Go package.
The analysis is static (`go/packages` and `go/types`): the analyzed code is never executed.

## Usage

```sh
go build -o bin/gogenzod .
./bin/gogenzod --ts 6 --output ./ts/types ./api
```

A package is designated by a directory (`./api`, or `./api/...` to include its subpackages) or by a Go
import path. Several packages can be given.

| Option | Purpose | Default |
| --- | --- | --- |
| `-c`, `--config` | configuration file | `gogenzod.yaml`, if present |
| `-o`, `--output` | directory of the generated files | required (option or file) |
| `--ts` | targeted TypeScript version (only 6 is accepted) | `6` |
| `-x`, `--exclude` | types not to generate | none |
| `-m`, `--map` | schema imposed on a type | none |
| `--no-validate` | ignore the `validate` tags | off |

## Configuration file

The settings can be written in `gogenzod.yaml`. The `gogenzod` command, without argument, then reads it
from the current directory; `--config` designates another file.

```yaml
# gogenzod.yaml
packages:
  - ./api/...
output: ./ts/types
ts: 6
exclude:
  - History
  - "*DTO"
map:
  com.Money: z.string()
no-validate: false
```

- Relative paths of the file start from **its** directory, those of the command line from the current one.
- The command line has priority: packages given as arguments, or an option, replace the value of the
  file. `--exclude` replaces the whole list, and `--no-validate=false` cancels `no-validate: true`.
  `--map` is the exception: its entries are added to those of the file, replacing those of the same type.
- An unknown key is an error, so that a typo does not go unnoticed.
- In YAML, a pattern starting with `*` must be quoted.

## Excluding types

```sh
gogenzod --output ./ts/types --exclude "History,com.Status,*DTO" ./api
```

Names are separated by commas, and the option can be repeated. A type is designated by its name
(`History`), preceded if needed by its package (`com.History`) or its import path
(`example.com/com.History`). The `*` and `?` wildcards are accepted.

- No schema is generated for an excluded type, nor for the types which only it references.
- A field of this type is kept, as `z.unknown()`.
- The fields of an excluded embedded struct stay in the struct which embeds it: they are part of its
  JSON.
- Excluding a generic type (`Page`) excludes all its instantiations.
- A name which matches no type is reported by a warning.

## Imposing a schema

```sh
gogenzod --output ./ts/types --map "com.Money=z.string()" --map "time.Time=z.coerce.date()" ./api
```

The schema of a type can be written by hand, in TypeScript. This is useful when a `MarshalJSON` method
cannot be read and gives `z.unknown()`. Types are designated as for `--exclude`, wildcards included.

- The expression is copied as is into the file of the type's package, with its TypeScript type and
  `parse` function: `export const MoneySchema = z.string();`. Fields of this type reference it.
- It may only use `z`. It is not checked by `gogenzod`: the TypeScript compiler reports its errors.
- A mapping replaces the definition of the type, including for well known types such as `time.Time`,
  and takes precedence over `--exclude`.
- Pointers, nil slices and `omitempty` still add `.nullable()` and `.optional()` around the schema. The
  other `validate` rules of a field of a mapped type are ignored, with a warning.
- A mapping of a string type also applies to map keys: the expression must then accept a string.
- A type alias is designated by the type it stands for.
- If several patterns designate a type, one without wildcard wins, then the longest.
- `--map` is repeatable, one type at a time: commas belong to the expression.

Quote the whole argument. With Windows PowerShell, write strings with single quotes inside the
expression (`"Color=z.enum(['red','blue'])"`): double quotes are lost. In YAML, quote an expression
holding `: ` or braces (`"z.object({ value: z.int() })"`).

## What is generated

- The exported `struct` types of the requested packages, and every type they reference, including those
  of other packages and other modules.
- One `.ts` file per Go package, plus an `index.ts` (`export * as <package>`).
- For each type: the schema, the TypeScript type and a function which validates a value.

```ts
export const UserSchema = z.object({
  id: z.int(),
});
export type User = z.infer<typeof UserSchema>;
export function parseUser(data: unknown): User {
  return UserSchema.parse(data);
}
```

`parseUser` throws a `ZodError` if the value is not valid.

The existing files of the output directory are not deleted: after a package is renamed, the old file
has to be removed by hand.

## Type mapping

The schemas describe the JSON written by `encoding/json` (`json` tags, `omitempty`, `omitzero`,
`string`, embedded structs).

| Go | Zod 4 |
| --- | --- |
| `string`, `bool`, `float*` | `z.string()`, `z.boolean()`, `z.number()` |
| `int*`, `uint*` | `z.int()`, `z.int().nonnegative()` |
| pointer | `.nullable()` |
| `omitempty`, `omitzero` | `.optional()` |
| slice, array | `z.array()`, with `.length(n)` for an array |
| `[]byte` | `z.base64()` |
| map | `z.record()`, or `z.partialRecord()` if the key is an enum |
| type with exported constants | `z.enum()` (strings) or `z.literal()` (numbers) |
| `time.Time`, `time.Duration` | `z.iso.datetime({ offset: true })`, `z.int()` |
| UUID (google, gofrs), `decimal.Decimal` | `z.guid()`, `z.string()` |
| `MarshalText` | `z.string()` |
| `MarshalJSON` | the type given to `json.Marshal`, otherwise `z.unknown()` |
| `any`, interface, `json.RawMessage` | `z.unknown()` |
| generic type `Page[User]` | `PageUserSchema` schema |

The Go comments of types and fields become JSDoc comments.

## Custom `MarshalJSON`

The form of the JSON is read from the code of the method: it is the type of the value given to
`json.Marshal` (temporary struct, `alias` type, field, etc.).

```go
func (h History) MarshalJSON() ([]byte, error) {
  tmp := struct {
    Epoch int64 `json:"epoch"`
  }{Epoch: h.At.Unix()}
  return json.Marshal(tmp) // The schema holds "epoch".
}
```

The deduction fails, with a warning, if the method builds the JSON in another way or if its `return`
statements encode different types.

With a pointer receiver (`func (h *History) MarshalJSON`), `encoding/json` does not call the method for
a non addressable value (`json.Marshal(h)`, value of a map). The schema assumes that it is called, and a
warning is a reminder of it. A value receiver avoids this trap.

## `validate` tags

The tags of [go-playground/validator](https://github.com/go-playground/validator) become Zod
constraints.

| Rule | Zod |
| --- | --- |
| `required` | mandatory and non null field; `""`, `0` and `false` refused (except for a pointer) |
| `omitempty`, `omitzero`, `omitnil` | the empty value is accepted without the other constraints |
| `min`, `max`, `len`, `gt`, `gte`, `lt`, `lte`, `eq`, `ne` | length, size or value (`time.Duration`: `1s`, `5m`) |
| `oneof` | `z.enum()`, `z.literal()` |
| `email`, `url`, `http_url`, `uuid`, `uuid4`, `ulid`, `jwt`, `base64`, `base64url` | Zod format |
| `ip`, `ipv4`, `ipv6`, `cidr`, `cidrv4`, `cidrv6`, `datetime` (RFC 3339 or `2006-01-02`) | Zod format |
| `alpha`, `alphanum`, `numeric`, `number`, `hexadecimal`, `hexcolor`, `ascii`, `printascii`, `e164` | regular expression of `validator` |
| `startswith`, `endswith`, `contains`, `excludes`, `lowercase`, `uppercase`, `unique` | equivalent constraint |
| `dive`, `keys`, `endkeys` | constraints on elements and keys |
| `a\|b` | `z.union()`, for string formats |

The `--no-validate` option ignores these tags: the schemas then only describe the JSON written by Go.
It suits API responses, which may hold values that validation refuses (`""` or `0` in a `required`
field). Enum types remain limited to their constants.

The other rules (comparisons between fields such as `eqfield`, `required_if`, custom rules, etc.) are
ignored with a warning.

Known differences with `validator`:

- an email address with accented letters (`é@exemple.fr`) is accepted by `validator`, refused by Zod;
- `z.url()` accepts some malformed URLs (`http:/a`) which `validator` refuses;
- in JavaScript, `min` and `max` count UTF-16 units: an emoji counts for 2, against 1 in Go;
- an enum type refuses any value outside its constants, even without a `oneof` rule.

## Known limitations

- **Zero value of enums**: a field which is not set holds `""` or `0` in Go. If there is no constant for
  this value, the schema refuses it.
- **Large integers**: `z.int()` refuses values beyond 2^53, which JavaScript does not represent exactly.
- **Bit flags**: a combination of constants (`FlagA | FlagB`) is refused.
- **Imports**: they are written without extension (`./common`), which suits a bundler
  (`"moduleResolution": "bundler"`), but not Node in ESM mode (`nodenext`).

## Development

```sh
go test ./...
golangci-lint run ./...
```

The test module is in `testdata/fixture`, and the expected output in `testdata/golden`. After a
deliberate change of the output:

```sh
go test ./internal/generator -update
```
