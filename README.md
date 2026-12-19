# TikTok-SSL-Unpin-IOS

A standalone Go tool that patches a TikTok iOS `.ipa` so its HTTPS traffic can be inspected with an intercepting proxy. It injects a small loader dylib that interposes on the certificate-trust APIs, neutralises the BoringSSL verification path, and re-signs every modified Mach-O binary with an ad-hoc signature.

Everything runs offline on your own machine: no Xcode project, no jailbroken device, no external tooling beyond the Go toolchain. The dylib and the signing tool (`ldid`) are embedded in the binary.

## What it does

- Rewrites the certificate-pinning checks that block a proxy's CA from being trusted.
- Injects `TLSUnpinner.dylib` into the app bundle and hooks it into the binaries that perform TLS verification.
- Byte-patches the BoringSSL framework's certificate chain check.
- Preserves entitlements and re-signs each patched binary.
- Repacks a complete, installable `.ipa`.

## Requirements

- Go 1.22 or newer
- macOS or Linux (any platform Go and the ARM64 patching logic run on; no macOS-specific dependencies)
- A `.ipa` of the TikTok app that you are authorised to analyse

Nothing else needs to be installed. `ldid` is shipped inside the binary as an embedded resource and is unpacked to a temporary file at runtime.

## Build

```bash
git clone https://github.com/zurazurazurazura/TikTok-SSL-Unpin-IOS.git
cd TikTok-SSL-Unpin-IOS
go build -o tiktok-unpin .
```

There are no third-party module dependencies, so `go mod download` is a no-op; the module is `tiktokssl` and every import resolves inside the repository.

## Usage

Pass the input IPA as the only argument:

```bash
./tiktok-unpin tiktok.ipa
```

On success the tool prints the name of the file it wrote and exits:

```
tiktok_patched.ipa
```

The output is written to the current working directory. Intermediate work happens in a temporary directory that is deleted when the run finishes, so a failed run leaves no partial app bundles behind. Any error goes to stderr with exit code 1.

You can also run it straight from source:

```bash
go run . tiktok.ipa
```

The tool takes exactly one argument. With zero or several it stops immediately with a usage message.

## How the patch is applied

The pipeline in `patcher/run.go` runs these steps in order.

1. The IPA is unzipped into a temporary directory, rejecting entries that escape the target path (absolute paths and `..`).
2. `Payload/*.app` is located, and the main executable inside it is identified by scanning for a 64-bit Mach-O that carries an `LC_MAIN` load command.
3. `TLSUnpinner.dylib` is decoded from the embedded blob and written to `<App>.app/Frameworks/`.
4. `ldid` is unpacked to a temporary file and used to sign the dylib ad-hoc.
5. Every 64-bit Mach-O in the app root, `Frameworks/` and `PlugIns/` is visited. A binary is patched only if it is the main executable, imports one of the intercepted security symbols, or is the BoringSSL framework.
6. Each modified binary is re-signed with `ldid`, keeping the entitlements that were read from the original binary beforehand.
7. The tree is zipped back into `tiktok_patched.ipa`, storing directories and symlinks and deflating regular files.

Two distinct techniques are used, depending on the target.

**Load-command injection.** The main executable gets an `LC_RPATH` of `@executable_path/Frameworks` if it does not already have one, plus an `LC_LOAD_DYLIB` entry for `@rpath/TLSUnpinner.dylib`. Other binaries that need the hook get a loader-relative path (`@loader_path/...`) so the dylib resolves correctly from nested framework directories. New load commands are appended into existing header padding and the header's command count and size are updated.

**Symbol interposition through fixups.** For binaries that import certificate-trust functions, the tool reads the chained-fixup table, finds the bind entries for those symbols, and rewrites their library ordinal to point at the newly injected dylib. The imports then resolve to the unpinner's implementations instead of the system frameworks. Both the classic (`DYLD_CHAINED_PTR_64`) and `DYLD_CHAINED_PTR_64_OFFSET` encodings are handled.

**BoringSSL patch.** `boringssl.framework/boringssl` is patched by matching a fixed 16-byte ARM64 instruction sequence and replacing it with one that reverses the branch condition of the certificate-verification check, so the failure path is no longer taken.

The intercepted symbols are listed in `patcher/globals.go` and cover the Security framework trust APIs (`SecTrustEvaluate`, `SecTrustEvaluateWithError`, `SecTrustCopyCertificateChain`, the anchor and policy setters and related functions) as well as the BoringSSL entry points (`SSL_set_verify`, `SSL_CTX_set_verify`, `X509_verify_cert`, `X509_STORE_set_flags`).

## Inspecting traffic

After installing the patched build on a test device:

1. Start your proxy and confirm it is listening on an address the device can reach.
2. Install the proxy's CA certificate on the device and enable full trust for it under Settings, General, About, Certificate Trust Settings. A profile that is installed but not trusted will not work.
3. Point the device's Wi-Fi proxy settings at your machine.
4. Launch the app. Requests should now appear in the proxy's history.

Burp Suite, Charles Proxy and mitmproxy all work for this. If traffic is still missing, check the CA trust setting before suspecting the patch.

## Notes on signing and installation

Patched binaries receive an ad-hoc signature, which is not valid for a normal, non-jailbroken device install on its own. To run the result on hardware you will typically re-sign the bundle with your own certificate and provisioning profile using a sideloading tool. The original entitlements are preserved through the patching step for exactly this reason.

Re-signing with a different identity will change the app's signature and, depending on your setup, may require removing any previous installation of the app first.

## Project layout

| Path | Purpose |
|---|---|
| `main.go` | Entry point; passes `os.Args` to the patcher |
| `patcher/run.go` | Orchestrates the full extract, patch, repack pipeline |
| `patcher/ipa.go` | Unzips the IPA, finds the app bundle and main executable, repacks the output |
| `patcher/macho.go` | Mach-O header parsing, load-command construction, header patching |
| `patcher/patch.go` | Per-binary decision logic and the BoringSSL byte patch |
| `patcher/fixups.go` | Chained-fixup parsing and import ordinal redirection |
| `patcher/sign.go` | Entitlement extraction and `ldid` signing |
| `patcher/globals.go` | Dylib name, intercepted symbol list, BoringSSL patch bytes |
| `patcher/embedded.go` | Base64-embedded dylib and `ldid` binaries |

## Troubleshooting

| Message | Meaning |
|---|---|
| `usage: ...` | The tool was run without exactly one IPA path |
| `no Payload/*.app found` | The archive is not a standard IPA layout |
| `no main executable found` | No 64-bit Mach-O with an `LC_MAIN` command in the app root |
| `not 64-bit mach-o` | A candidate binary is 32-bit or not a Mach-O at all |
| `not enough header padding` | No room for an extra load command; the binary needs more header space |
| `header padding not empty` | The header slot intended for the new command already holds data |
| `bad load commands size` | The Mach-O header is malformed or truncated |

If a future TikTok release changes its binary layout, the fixed BoringSSL byte pattern will stop matching. That is not an error: the run simply skips that patch, and the import-level interposition still applies. A version that ships different frameworks may need the symbol list updated.

## Limitations

- Targets ARM64 iOS binaries only.
- Patches are tied to the app version they were derived from; updates routinely invalidate the BoringSSL pattern.
- Only certificate pinning is addressed. Jailbreak detection, integrity checks and other protections are untouched.
- The injected dylib ships as a prebuilt blob, so its behaviour cannot be audited from source in this repository.

## Disclaimer

This project is intended strictly for educational purposes, authorised security research, and application debugging on apps and accounts you own or have explicit permission to test.

Intercepting traffic from an app you do not control may violate its terms of service and, in some jurisdictions, computer-misuse law. Certificate pinning exists to protect users; disabling it on someone else's account or device is not authorised research.

The author accepts no responsibility for misuse or for any damage arising from the use of this software. You are responsible for how you use it.

## License

No license file is currently included in this repository, which means the default all-rights-reserved position applies. If you intend others to reuse the code, add a `LICENSE` file.
