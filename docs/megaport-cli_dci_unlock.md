# unlock

Unlock a DCI

## Description

Unlock a DCI, so that it can be changed or cancelled again.

This command unlocks the DCI (its two Ports and its VXC) as one item. You cannot lock or unlock a Port or VXC of a DCI on its own. If the DCI is not locked, the command makes no change.

### Example Usage

```sh
  megaport-cli dci unlock a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d
```

## Usage

```sh
megaport-cli dci unlock [flags]
```


## Parent Command

* [megaport-cli dci](megaport-cli_dci.md)
## Flags

| Name | Shorthand | Default | Description | Required |
|------|-----------|---------|-------------|----------|

