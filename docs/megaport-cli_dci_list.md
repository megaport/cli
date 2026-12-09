# list

List all DCIs

## Description

List all DCIs of your company in the Megaport API.

This command shows the UID, name, term, active state, lock state, and service level reference of each DCI. By default, only active DCIs are shown.

### Optional Fields
  - `include-inactive`: Include cancelled DCIs
  - `limit`: Maximum number of results to display (0 = unlimited)
  - `name`: Filter DCIs by name (partial match)

### Example Usage

```sh
  megaport-cli dci list
  megaport-cli dci list --name "Sydney"
  megaport-cli dci list --include-inactive
  megaport-cli dci list --limit 10
```

## Usage

```sh
megaport-cli dci list [flags]
```


## Parent Command

* [megaport-cli dci](megaport-cli_dci.md)

## Aliases

* ls
## Flags

| Name | Shorthand | Default | Description | Required |
|------|-----------|---------|-------------|----------|
| `--include-inactive` |  | `false` | Include cancelled DCIs | false |
| `--limit` |  | `0` | Maximum number of results to display (0 = unlimited) | false |
| `--name` |  |  | Filter DCIs by name (partial match) | false |

