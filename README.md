# TikTok-SSL-Unpin-IOS

A Go-based tool for patching the TikTok iOS application to disable SSL certificate pinning, allowing HTTPS traffic to be inspected through an intercepting proxy.

Features
	•	SSL Pinning Bypass — Patches TikTok’s iOS application to bypass SSL certificate pinning.
	•	Automated Patching — Handles the patching process through a single executable.
	•	Lightweight — Written in Go with minimal dependencies.
	•	iOS Support — Designed specifically for the TikTok iOS application.

Requirements
	•	Go 1.21+
	•	macOS or Linux
	•	TikTok iOS application (IPA)

Installation

Clone the repository:

git clone https://github.com/zurazurazurazura/TikTok-SSL-Unpin-IOS.git
cd TikTok-SSL-Unpin-IOS

Install dependencies:

go mod download

Building

Build the executable:

go build -o tiktok-unpin .

Run the compiled binary:

./tiktok-unpin

Usage

The tool executes its patching workflow through the patcher package.

./tiktok-unpin

For additional usage information, consult the source code.

How It Works

TikTok implements SSL certificate pinning to prevent connections from being intercepted using standard HTTPS proxy tools.

This project modifies the relevant application components to bypass those checks, making it possible to inspect HTTPS traffic using tools such as:
	•	Burp Suite
	•	Charles Proxy
	•	mitmproxy

This is useful for application security research, debugging, and understanding TikTok’s network communication.

Disclaimer

This project is intended strictly for educational purposes, authorized security research, and application debugging.

Only use it on applications and accounts you own or have explicit permission to test.

The author is not responsible for misuse or any damage resulting from the use of this software.

License

See the repository for licensing information.
