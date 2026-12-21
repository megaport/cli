# dci

Buy, list, view, lock, unlock, update, and cancel Data Centre Interconnects (DCIs) in the Megaport API

## Description

Buy, list, view, lock, unlock, update, and cancel Data Centre Interconnects (DCIs) in the Megaport API.

A DCI is two Ports joined by one VXC. Megaport orders, prices, bills, locks, and cancels a DCI as one item. Use these commands to buy a DCI, list your DCIs, get the details of a DCI, check its status, lock and unlock it, change its name or service level reference, and cancel it.

### Example Usage

```sh
  megaport-cli dci list
  megaport-cli dci get [dciUID]
  megaport-cli dci status [dciUID]
  megaport-cli dci buy --interactive
  megaport-cli dci update [dciUID] --name "Updated DCI"
  megaport-cli dci lock [dciUID]
  megaport-cli dci unlock [dciUID]
  megaport-cli dci cancel [dciUID]
```

## Usage

```sh
megaport-cli dci [flags]
```


## Flags

| Name | Shorthand | Default | Description | Required |
|------|-----------|---------|-------------|----------|

## Subcommands
* [buy](megaport-cli_dci_buy.md)
* [cancel](megaport-cli_dci_cancel.md)
* [get](megaport-cli_dci_get.md)
* [list](megaport-cli_dci_list.md)
* [lock](megaport-cli_dci_lock.md)
* [status](megaport-cli_dci_status.md)
* [unlock](megaport-cli_dci_unlock.md)
* [update](megaport-cli_dci_update.md)

