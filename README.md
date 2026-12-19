# TikTok SSL Unpinning for iOS

A command-line patcher that modifies an unmodified TikTok iOS IPA for traffic inspection and security testing.

The patcher extracts the IPA, adds `TLSUnpinner.dylib` to the app, updates affected Mach-O binaries, patches BoringSSL certificate verification, preserves entitlements, re-signs modified binaries with the embedded `ldid`, and writes the result as `tiktok_patched.ipa`.

> [!WARNING]
> Use this tool only with applications and devices you own or are authorized to test. Modifying or redistributing a proprietary application may violate its terms of service or local law.

## Features

- Adds an embedded TLS unpinning dylib to the app bundle.
- Redirects supported Security.framework and OpenSSL/BoringSSL imports to the injected library.
- Patches the BoringSSL framework used by TikTok.
- Processes the main executable and Mach-O binaries under `Frameworks` and `PlugIns`.
- Extracts existing entitlements and reapplies them to modified binaries.
- Uses an embedded copy of `ldid`, so no external `ldid` installation is required.
- Produces a conventional `.ipa` archive containing the patched app.

## Requirements

- Go 1.22 or newer
- A TikTok IPA for iOS
- An iOS signing and sideloading workflow if the patched app must be installed on a device

The patching tool currently accepts exactly one input path. There are no additional command-line flags.

## Build

Clone the repository and build the binary:

```bash
git clone https://github.com/zurazurazurazura/TikTok-SSL-Unpin-IOS.git
cd TikTok-SSL-Unpin-IOS
go build -o tiktok-patcher .
```

You can also run it directly without building:

```bash
go run main.go /path/to/tiktok.ipa
```

## Usage

Pass the IPA path to the executable:

```bash
./tiktok-patcher /path/to/tiktok.ipa
```

Or, with Go:

```bash
go run main.go /path/to/tiktok.ipa
```

The output is written to `tiktok_patched.ipa` in the current working directory:

```text
tiktok_patched.ipa
```

Any existing file with that name is replaced.

## Installation

Installing the resulting IPA still requires an iOS signing workflow. The patched IPA contains ad-hoc code signatures, and the device-specific provisioning profile and signing identity must be applied by a compatible sideloading tool.

Common signing methods include:

- Xcode
- Sideloadly
- AltStore
- A compatible signing service

Sign, transfer, and install `tiktok_patched.ipa` according to the requirements of your chosen signing method.

## How It Works

1. Safely extracts `Payload/*.app` from the source IPA.
2. Finds the app's main Mach-O executable.
3. Adds `TLSUnpinner.dylib` to `Payload/<App>.app/Frameworks`.
4. Adds a framework runpath and the dylib load command where required.
5. Redirects known certificate-validation symbols in binaries that use TLS or Security.framework APIs.
6. Searches the BoringSSL framework for a known verification instruction pattern and patches it.
7. Reads and reapplies entitlements for modified Mach-O binaries.
8. Re-signs modified binaries and packages the extracted app back into `tiktok_patched.ipa`.

The patcher processes 64-bit Mach-O binaries in the main executable, `Frameworks`, and `PlugIns` directories.

## Limitations

- Compatibility depends on the TikTok IPA's binary layout and Mach-O load-command padding.
- The tool does not support arbitrary third-party apps.
- Existing signatures are not treated as a final install signature. A valid iOS signing method is still required for installation.
- Updates to TikTok may change the executable or framework layout and require new patching support.
- The tool may leave binaries unchanged if it cannot find the expected imports or instruction pattern.
- On unsupported or malformed IPA structures, the command exits with an error.

## Troubleshooting

### Usage error

If the command reports `usage: go run main.go tiktok.ipa`, supply exactly one IPA path:

```bash
go run main.go ./TikTok.ipa
```

### `no Payload/*.app found`

The input is not a standard iOS IPA, or it does not contain an app bundle in `Payload`.

### `no main executable found`

The app bundle does not contain a detectable 64-bit Mach-O executable at the expected location.

### `not enough header padding`

The patcher could not add a load command because the target binary has insufficient Mach-O header padding. This is commonly caused by an incompatible app build.

### Sideloading failure

Verify that:

- the IPA has been signed for the target iOS device;
- your provisioning profile includes the app's bundle identifier;
- the signing certificate and device are not expired or revoked;
- any signing tool has been run correctly and its warnings have been reviewed.

## Development

Format and build the project:

```bash
gofmt -w .
go build ./...
```

Run it against a test IPA:

```bash
go run main.go /path/to/test.ipa
```
