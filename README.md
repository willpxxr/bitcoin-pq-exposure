# bitcoin-pq-exposure

A read-only Cobra/Viper CLI for auditing **long-exposure quantum risk** in Bitcoin wallets from an extended public key (xpub) or an export of unspent transaction outputs (UTXOs).

It answers a narrow question: **is a public key, or a script containing public keys, already visible on-chain?** It does not predict quantum-computing timelines and does not label any existing Bitcoin signature scheme as fully post-quantum.

## Exposure labels

| Exposure | Meaning |
| --- | --- |
| `exposed` | A CRQC with enough time could attempt elliptic-curve private-key recovery from visible public-key material. |
| `hash-hidden` | No earlier spend was found, so the key/script is still behind a hash on-chain. This reduces long-exposure risk only; a future spend reveals key material and remains vulnerable to short-exposure attacks. |
| `unknown` | The script is unrecognized or address history was not checked. Do not interpret this as safe. |

P2PK and bare multisig expose public keys directly. Every Taproot (P2TR) output exposes an output public key. P2PKH, P2SH, P2WPKH, and P2WSH are hash-hidden only until a spend reveals their key or redeem/witness script; receiving again at an address after spending from it creates long-exposure risk.

An offline UTXO-only audit therefore reports hashed script types as `unknown` unless history checking is enabled. An xpub scan always needs blockchain history.

> **Warning:** Moving funds to a fresh hash-hidden address only addresses long-exposure risk; it is not a post-quantum migration. Do not send funds to proposed new script types before consensus activation and mature wallet support. Independently verify important results and keep tested backups before moving funds.

Sharing an xpub or descriptor can reveal public keys even where the blockchain only contains their hashes. This tool assesses on-chain exposure; it cannot know everywhere an xpub, public key, signed message, redeem script, or descriptor has been shared.

## Install

```sh
go install github.com/willpxxr/bitcoin-pq-exposure@latest
```

Or download a platform archive from [GitHub Releases](https://github.com/willpxxr/bitcoin-pq-exposure/releases).

## Audit a UTXO export

Accepted input is CSV, a JSON array, or a JSON object with a `utxos` array. Use `-` for standard input.

CSV example:

```csv
address,txid,vout,value,scriptPubKey
bc1q...,0123abcd...,0,125000,
```

The usual columns are `address`, `txid`, `vout`, `value`, and optional raw hex `scriptPubKey`. Common aliases such as `transaction_id`, `outputIndex`, and `amount` are accepted; matching is case-insensitive and ignores spaces, dashes, and underscores. Values are preserved exactly as exported. If both address and script are supplied, they must agree.

```sh
# Fully offline: direct-key scripts are classified, history-dependent ones are unknown.
bitcoin-pq-exposure utxos export.csv

# Check all visible confirmed and current-mempool address history as well.
bitcoin-pq-exposure utxos export.csv --esplora-url http://127.0.0.1:3002

# Machine-readable output.
bitcoin-pq-exposure utxos export.json --esplora-url http://127.0.0.1:3002 -o json
```

## Audit an account xpub

Only public extended keys are accepted; never supply a seed phrase or xprv. Each xpub must be the **account-level** key whose children are `/0/i` (receive) and `/1/i` (change). The script type is required because an xpub alone does not encode whether addresses are BIP-44 legacy, BIP-49 nested SegWit, BIP-84 native SegWit, or BIP-86 Taproot.

Pass multiple xpubs to scan several accounts in one invocation. Positional xpubs share the selected `--address-type`; configured xpubs each have their own address type, so mixed wallet types can be scanned together. Each result includes `wallet: 1`, `wallet: 2`, etc. according to argument or configuration order, plus its `/change/index` derivation. The xpub itself is not included in output.

```sh
bitcoin-pq-exposure xpub 'xpub...' 'xpub...' \
  --address-type p2wpkh \
  --esplora-url http://127.0.0.1:3002
```

Address types are `p2pkh`, `p2sh-p2wpkh`, `p2wpkh`, and `p2tr`. Discovery stops independently on each branch after 20 consecutive unused addresses. Tune `--gap-limit` and `--max-index` for unusual wallets. Multisig wallet xpubs, arbitrary descriptors, hardened paths below the supplied key, and SLIP-132 `ypub`/`zpub` forms are not currently supported; export UTXOs from those wallets instead.

Esplora-derived `value` fields are retained as exported (satoshis), while aggregate totals are formatted exactly in BTC. JSON reports include `summary.total_btc` and per-wallet `summary.wallet_totals`; table reports show the same totals at the bottom. Use `--value-unit sats` or `value-unit: sats` when importing UTXOs whose values are satoshis; imported values default to BTC.

### Privacy

The xpub itself is parsed locally and is **not** sent to Esplora. However, every queried address is disclosed to the configured server, which can link the addresses as one wallet. Prefer your own trusted Esplora instance over a public API. Network access is opt-in through `esplora-url` or an ordered `esplora-urls` failover pool; there is no public default endpoint and no telemetry in the CLI. If both are set, `esplora-url` is the primary provider and `esplora-urls` are fallbacks. Requests receiving transport errors, HTTP 429, or temporary 5xx responses are retried with bounded exponential backoff and move to the next provider; successful providers remain active. Each request shares one retry budget across the pool, and the command fails only if the pool cannot complete the request. Cache entries are isolated by provider, so switching providers never serves one provider's chain data as another's. Endpoints are deduplicated. Be aware that retries can disclose the same address lookup to multiple providers.

Example:

```yaml
esplora-urls:
  - https://blockstream.info/api
  - https://mempool.space/api
```

An Esplora `Retry-After` header takes precedence over backoff timing. Progress messages report endpoint changes on stderr.

Successful responses are cached locally so restarting a failed scan skips completed requests and retries only failed/future ones. Address `/txs` and `/utxo` snapshots are reused for **15 minutes** because new spends change their meaning; confirmed `/txs/chain/...` history pages remain cached indefinitely for future scans. Completing a scan removes recent snapshots while preserving confirmed-chain history. Resuming reuses a recent snapshot, so it can miss transactions seen by Esplora during the 15-minute window. Clear the file after a deep reorg or when changing cache providers. The cache contains derived addresses and transaction data (never xpubs), is written with `0600` permissions under the gitignored `.cache` directory, and can be disabled with `--resume-cache=` or `resume-cache: ""`.

## Viper configuration and environment

Flags override environment variables, which override YAML configuration. Copy [`bitcoin-pq-exposure.example.yaml`](bitcoin-pq-exposure.example.yaml) to `bitcoin-pq-exposure.yaml`, or pass another file with `--config`.

```yaml
network: mainnet
output: table
progress: true
timeout: 60s
resume-cache: .cache/esplora-responses.json
esplora-url: http://127.0.0.1:3002
xpubs:
  - xpub: "xpub..."
    address-type: p2wpkh
  - xpub: "xpub..."
    address-type: p2tr
gap-limit: 20
max-index: 1000
```

With xpubs in YAML, no positional keys are needed; positional xpubs override the configured list:

```sh
bitcoin-pq-exposure xpub --config bitcoin-pq-exposure.yaml
```

Wallet numbers follow the YAML list order. Each configured object requires both `xpub` and `address-type`; `--address-type` applies only to positional arguments. Live address and retry progress is written to stderr, so it does not contaminate table or JSON report output on stdout. Disable it with `--progress=false` or `progress: false` in YAML. Xpubs are privacy-sensitive, so the default `bitcoin-pq-exposure.yaml` filename is gitignored. Do not commit your populated wallet configuration.

The environment prefix is `BITCOIN_PQ_EXPOSURE`, with dashes replaced by underscores, for example:

```sh
export BITCOIN_PQ_EXPOSURE_ESPLORA_URL=http://127.0.0.1:3002
export BITCOIN_PQ_EXPOSURE_ADDRESS_TYPE=p2wpkh
```

Networks are `mainnet`, `testnet`, `signet`, and `regtest`.

## Reproducibility, SBOMs, and attestations

Tagged `v*` releases build static binaries for Linux, macOS, and Windows on amd64 and arm64. GoReleaser publishes `.tar.gz` archives (`.zip` on Windows), SHA-256 `checksums.txt`, and one SPDX JSON SBOM per archive to GitHub Releases.

Every job runs Harden-Runner with a blocking egress policy and a minimal per-workflow network allowlist. Dependencies are locked in `.github/workflows/actions.lock`; dependency pull requests are handled by Dependabot.

GitHub Actions creates an OIDC-based build-provenance attestation for every artifact listed in `checksums.txt`; no long-lived signing key is required.

### Download and verify a release

Install and authenticate the [GitHub CLI](https://cli.github.com/) before downloading a release. Choose the archive for your platform:

| Platform | `OS` | `ARCH` | Archive suffix |
| --- | --- | --- | --- |
| macOS | `darwin` | `arm64` or `amd64` | `.tar.gz` |
| Linux | `linux` | `arm64` or `amd64` | `.tar.gz` |
| Windows | `windows` | `arm64` or `amd64` | `.zip` |

For example, this downloads the macOS Apple Silicon release into a new directory. Replace `VERSION`, `OS`, `ARCH`, and the archive extension for another release or platform:

```sh
VERSION=0.1.3
OS=darwin
ARCH=arm64
ARCHIVE="bitcoin-pq-exposure_${VERSION}_${OS}_${ARCH}.tar.gz"
DOWNLOAD_DIR="bitcoin-pq-exposure-${VERSION}-${OS}-${ARCH}"

gh release download "v${VERSION}" \
  --repo willpxxr/bitcoin-pq-exposure \
  --pattern "$ARCHIVE" \
  --pattern "checksums.txt" \
  --dir "$DOWNLOAD_DIR"
cd "$DOWNLOAD_DIR"
```

Check the archive against its SHA-256 entry **before extracting or running it**:

```sh
# macOS
grep -F "  ${ARCHIVE}" checksums.txt | shasum -a 256 -c -

# Linux uses this instead:
# grep -F "  ${ARCHIVE}" checksums.txt | sha256sum -c -
```

Then verify that the exact archive digest was attested by this repository's release workflow for the expected tag:

```sh
gh attestation verify "$ARCHIVE" \
  --repo willpxxr/bitcoin-pq-exposure \
  --signer-workflow "willpxxr/bitcoin-pq-exposure/.github/workflows/release.yml@refs/tags/v${VERSION}"
```

The attestation check cryptographically verifies the build provenance and ensures that the local archive matches the attested digest. It verifies the **archive**, not a separately extracted executable. Once both checks pass, extract it and check that the binary runs:

```sh
# macOS/Linux
tar -xzf "$ARCHIVE"
./bitcoin-pq-exposure --version

# Windows PowerShell, after setting $archive to the .zip filename:
# Expand-Archive -Path $archive -DestinationPath extracted
# .\extracted\bitcoin-pq-exposure.exe --version
```

Inspect an SBOM with any SPDX-compatible tool. The SBOMs describe dependencies found in each packaged binary.

To cut a release after the release workflow is on the default branch:

```sh
git tag v0.1.0
git push origin v0.1.0
```

## Development

```sh
go test ./...
go vet ./...
gh actions-lock --verify
goreleaser check
goreleaser release --snapshot --clean
```

The snapshot build requires Syft on `PATH` for SBOM generation. Release configuration is in [`.goreleaser.yaml`](.goreleaser.yaml).

GitHub Actions dependencies are locked in [`.github/workflows/actions.lock`](.github/workflows/actions.lock). After changing any `uses:` reference, regenerate the lockfile with [GitHub's `gh-actions-lock` extension](https://github.com/github/gh-actions-lock), then verify it:

```sh
gh extension install github/gh-actions-lock
gh actions-lock
gh actions-lock --verify
```

The verification workflow runs the same upstream check on pushes and pull requests. `gh actions-lock --verify-local` is available for an offline coverage check, but does not verify that locked commits still match upstream refs.

The classification model follows the long/short-exposure distinction in draft [BIP-360](https://github.com/bitcoin/bips/blob/master/bip-0360.mediawiki). BIP-360/P2MR remains a proposal, not a destination this tool recommends using today.
