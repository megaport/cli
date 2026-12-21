# lock

Lock a DCI

## Description

Lock a DCI, so that nobody can change or cancel it until it is unlocked.

This command locks the DCI (its two Ports and its VXC) as one item. You cannot lock or unlock a Port or VXC of a DCI on its own. If the DCI is already locked, the command makes no change.

### Important Notes
  - You cannot lock a cancelled DCI

### Example Usage

```sh
  megaport-cli dci lock a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d
```

## Usage

```sh
megaport-cli dci lock [flags]
```


## Parent Command

* [megaport-cli dci](megaport-cli_dci.md)
## Flags

| Name | Shorthand | Default | Description | Required |
|------|-----------|---------|-------------|----------|

