# dci

Buy, list, view, update, and cancel Data Centre Interconnects (DCIs) in the Megaport API

## Description

Buy, list, view, update, and cancel Data Centre Interconnects (DCIs) in the Megaport API.

A DCI is two Ports joined by one VXC. Megaport orders, prices, bills, and cancels a DCI as one item. Use these commands to buy a DCI, list your DCIs, get the details of a DCI, check its status, change its name or service level reference, and cancel it.

### Example Usage

```sh
  megaport-cli dci list
  megaport-cli dci get [dciUID]
  megaport-cli dci status [dciUID]
  megaport-cli dci buy --interactive
  megaport-cli dci update [dciUID] --name "Updated DCI"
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
* [status](megaport-cli_dci_status.md)
* [update](megaport-cli_dci_update.md)

