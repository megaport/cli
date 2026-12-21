# cancel

Cancel a DCI

## Description

Cancel a DCI in the Megaport API.

This command cancels the whole DCI as one item: both Ports and the VXC. The cancellation is immediate. The DCI stays in your account as inactive, and 'dci list --include-inactive' shows it.

Before the confirmation, the command gets the early termination fee from the API and shows it.

### Optional Fields
  - `cancellation-comment`: Comment recorded with the cancellation (maximum 400 characters)
  - `cancellation-reason`: Reason for the cancellation (MOVED_TO_CLOUD_NATIVE_SOL, OTHER, PRICING, PRODUCT_PERFORMANCE, PROJECT_ENDED, PROOF_OF_CONCEPT, SERVICE_MOVED, SERVICE_ORDERED_IN_ERROR, SWITCHING_PROVIDER)
  - `force`: Skip the early termination fee check and the confirmation prompt

### Important Notes
  - This command cancels both Ports and the VXC of the DCI
  - A cancellation before the end of the term can charge an early termination fee. With --force, the command does not show the fee
  - The command refuses to cancel a DCI that is locked or already cancelled
  - Every cancellation reason requires a cancellation comment

### Example Usage

```sh
  megaport-cli dci cancel a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d
  megaport-cli dci cancel a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d --force
  megaport-cli dci cancel a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d --cancellation-reason PROJECT_ENDED --cancellation-comment "Migration complete"
```

## Usage

```sh
megaport-cli dci cancel [flags]
```


## Parent Command

* [megaport-cli dci](megaport-cli_dci.md)
## Flags

| Name | Shorthand | Default | Description | Required |
|------|-----------|---------|-------------|----------|
| `--cancellation-comment` |  |  | Comment recorded with the cancellation (maximum 400 characters) | false |
| `--cancellation-reason` |  |  | Reason for the cancellation (MOVED_TO_CLOUD_NATIVE_SOL, OTHER, PRICING, PRODUCT_PERFORMANCE, PROJECT_ENDED, PROOF_OF_CONCEPT, SERVICE_MOVED, SERVICE_ORDERED_IN_ERROR, SWITCHING_PROVIDER) | false |
| `--force` | `-f` | `false` | Skip the early termination fee check and the confirmation prompt | false |

