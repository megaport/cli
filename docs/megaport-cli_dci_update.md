# update

Update the name or the service level reference of a DCI

## Description

Update a DCI in the Megaport API.

This command changes the name, the service level reference, or both. A flag or a JSON field that you leave out keeps its current value. An empty service level reference clears it. The command shows the changes after the update.

### Optional Fields
  - `name`: The new name of the DCI
  - `service-level-reference`: The new service level reference (maximum 255 characters). An empty value clears it

### Important Notes
  - At least one update flag must be provided when not using --interactive, --json, or --json-file
  - To clear the service level reference, give an empty value: --service-level-reference "". The interactive mode cannot clear it
  - The name cannot be empty
  - The API refuses to update a locked DCI
  - The API refuses a change of the service level reference while the DCI is inactive or one of its Ports or its VXC is locked

### Example Usage

```sh
  megaport-cli dci update a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d --interactive
  megaport-cli dci update a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d --name "Updated DCI"
  megaport-cli dci update a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d --service-level-reference "PO-5678"
  megaport-cli dci update a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d --service-level-reference ""
  megaport-cli dci update a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d --json '{"name":"Updated DCI","serviceLevelReference":"PO-5678"}'
  megaport-cli dci update a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d --json-file ./update-dci-config.json
```
### JSON Format Example
```json
{
  "name": "Updated DCI",
  "serviceLevelReference": "PO-5678"
}

```

## Usage

```sh
megaport-cli dci update [flags]
```


## Parent Command

* [megaport-cli dci](megaport-cli_dci.md)
## Flags

| Name | Shorthand | Default | Description | Required |
|------|-----------|---------|-------------|----------|
| `--generate-skeleton` |  | `false` | Print a JSON skeleton template for --json or --json-file input and exit | false |
| `--interactive` | `-i` | `false` | Use interactive mode with prompts | false |
| `--json` |  |  | JSON string containing configuration | false |
| `--json-file` |  |  | Path to JSON file containing configuration | false |
| `--name` |  |  | New DCI name | false |
| `--service-level-reference` |  |  | New service level reference (an empty value clears it) | false |

