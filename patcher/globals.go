package patcher

import (
	"encoding/binary"
	"strings"
)

const DylibName = "TLSUnpinner.dylib"

var le = binary.LittleEndian

var sslSymbols = map[string]bool{
	"SecTrustEvaluate":                  true,
	"SecTrustEvaluateWithError":         true,
	"SecTrustGetTrustResult":            true,
	"SecTrustCopyCertificateChain":      true,
	"SecTrustGetCertificateCount":       true,
	"SecTrustGetCertificateAtIndex":     true,
	"SecTrustCreateWithCertificates":    true,
	"SecTrustSetAnchorCertificates":     true,
	"SecTrustSetAnchorCertificatesOnly": true,
	"SecTrustSetExceptions":             true,
	"SecTrustSetPolicies":               true,
	"SSL_set_verify":                    true,
	"SSL_CTX_set_verify":                true,
	"SSL_set_verify_depth":              true,
	"X509_STORE_set_flags":              true,
	"X509_verify_cert":                  true,
}

var boringsslOrig = []byte{
	0x1f, 0x04, 0x00, 0x71,
	0x40, 0x08, 0x00, 0x54,
	0xe0, 0x03, 0x00, 0x35,
	0x88, 0xee, 0x42, 0xf9,
}

var boringsslPatched = []byte{
	0x00, 0x08, 0x00, 0x71,
	0x41, 0x00, 0x00, 0x54,
	0xe0, 0x03, 0x00, 0x35,
	0x88, 0xee, 0x42, 0xf9,
}

func isBoringsslImage(path string) bool {
	return strings.HasSuffix(path, "boringssl.framework/boringssl")
}
