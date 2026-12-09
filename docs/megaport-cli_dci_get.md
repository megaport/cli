# get

Get details for a single DCI

## Description

Get details for a single DCI from the Megaport API.

This command shows the DCI, its term and price, and the UIDs of its Ports and VXC. You need to provide the UID of the DCI as an argument.

### Important Notes
  - The table and XML output leave out some fields. Use --output json or --output csv to see all fields

### Example Usage

```sh
  megaport-cli dci get a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d
  megaport-cli dci get a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d --output json
  megaport-cli dci get a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d --watch
```

## Usage

```sh
megaport-cli dci get [flags]
```


## Parent Command

* [megaport-cli dci](megaport-cli_dci.md)

## Aliases

* show
## Flags

| Name | Shorthand | Default | Description | Required |
|------|-----------|---------|-------------|----------|
| `--interval` |  | `5s` | Polling interval for --watch mode (e.g. 5s, 1m) | false |
| `--watch` | `-w` | `false` | Continuously poll and display resource status (Ctrl+C to stop) | false |

