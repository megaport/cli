# buy

Buy a DCI through the Megaport API

## Description

Buy a DCI through the Megaport API.

This command orders a Port at each end and a VXC between them as one item. The speed of the DCI is the rate limit of the VXC. Both Ports take the smallest Port speed that can carry the DCI speed and that both locations offer. Both Ports and the VXC take the same term and auto-renew setting. The command prints the UID of the new DCI.

### Required Fields
  - `a-end-location-id`: The ID of the location of the A-End Port
  - `b-end-location-id`: The ID of the location of the B-End Port
  - `name`: The name of the DCI
  - `speed`: The speed of the DCI in Mbps (1000, 10000, 25000, 50000, 100000, or 400000)
  - `term`: The term of the DCI (12, 24, 36, 48, or 60 months)

### Optional Fields
  - `a-end-diversity-zone`: The diversity zone for the A-End Port (red, blue)
  - `auto-renew`: Whether to renew the term automatically
  - `b-end-diversity-zone`: The diversity zone for the B-End Port (red, blue)
  - `service-level-reference`: A service level reference for the DCI (maximum 255 characters)

### Important Notes
  - Required flags (name, a-end-location-id, b-end-location-id, speed, term) can be skipped when using --interactive, --json, or --json-file
  - If you omit the diversity zone of a Port, Megaport selects the diversity zone. When only one zone of the location offers the Port speed, the command orders the Port in that zone
  - The A-End and the B-End must be in different locations
  - Both locations must offer a Port that can carry the speed. The command checks this before it places the order
  - The Ports of a DCI can be larger than the DCI speed. The confirmation shows the Port speed before you order. Without a confirmation, the command prints the Port speed before it orders

### Example Usage

```sh
  megaport-cli dci buy --interactive
  megaport-cli dci buy --name "My DCI" --a-end-location-id 123 --b-end-location-id 456 --speed 10000 --term 12
  megaport-cli dci buy --name "My DCI" --a-end-location-id 123 --b-end-location-id 456 --speed 10000 --term 12 --auto-renew --service-level-reference "PO-1234"
  megaport-cli dci buy --json '{"name":"My DCI","aEndLocationId":123,"bEndLocationId":456,"speed":10000,"term":12}'
  megaport-cli dci buy --json-file ./dci-config.json
```
### JSON Format Example
```json
{
  "name": "My DCI",
  "aEndLocationId": 123,
  "bEndLocationId": 456,
  "speed": 10000,
  "term": 12,
  "autoRenewTerm": true,
  "serviceLevelReference": "PO-1234",
  "aEndDiversityZone": "blue",
  "bEndDiversityZone": "red"
}

```

## Usage

```sh
megaport-cli dci buy [flags]
```


## Parent Command

* [megaport-cli dci](megaport-cli_dci.md)
## Flags

| Name | Shorthand | Default | Description | Required |
|------|-----------|---------|-------------|----------|
| `--a-end-diversity-zone` |  |  | Diversity zone for the A-End Port (red, blue). If you omit it, Megaport selects the diversity zone | false |
| `--a-end-location-id` |  | `0` | The ID of the location of the A-End Port | true |
| `--auto-renew` |  | `false` | Whether to automatically renew the contract term | false |
| `--b-end-diversity-zone` |  |  | Diversity zone for the B-End Port (red, blue). If you omit it, Megaport selects the diversity zone | false |
| `--b-end-location-id` |  | `0` | The ID of the location of the B-End Port | true |
| `--generate-skeleton` |  | `false` | Print a JSON skeleton template for --json or --json-file input and exit | false |
| `--interactive` | `-i` | `false` | Use interactive mode with prompts | false |
| `--json` |  |  | JSON string containing configuration | false |
| `--json-file` |  |  | Path to JSON file containing configuration | false |
| `--name` |  |  | The name of the DCI | true |
| `--no-wait` |  | `false` | Do not wait for provisioning to complete | false |
| `--service-level-reference` |  |  | A service level reference for the DCI | false |
| `--speed` |  | `0` | The speed of the DCI in Mbps (1000, 10000, 25000, 50000, 100000, or 400000) | true |
| `--term` |  | `0` | The term of the DCI (12, 24, 36, 48, or 60 months) | true |
| `--yes` | `-y` | `false` | Skip confirmation prompt for purchase | false |

