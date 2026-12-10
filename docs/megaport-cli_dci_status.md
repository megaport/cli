# status

Check the provisioning status of a DCI

## Description

Check the provisioning status of a DCI through the Megaport API.

This command shows only the status information of a DCI. The API calculates the status of a DCI from the status of its Ports and VXC.

### Example Usage

```sh
  megaport-cli dci status a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d
  megaport-cli dci status a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d --watch
  megaport-cli dci status a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d --watch --interval 10s
```

## Usage

```sh
megaport-cli dci status [flags]
```


## Parent Command

* [megaport-cli dci](megaport-cli_dci.md)

## Aliases

* st
## Flags

| Name | Shorthand | Default | Description | Required |
|------|-----------|---------|-------------|----------|
| `--interval` |  | `5s` | Polling interval for --watch mode (e.g. 5s, 1m) | false |
| `--watch` | `-w` | `false` | Continuously poll and display resource status (Ctrl+C to stop) | false |

