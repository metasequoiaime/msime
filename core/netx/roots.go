package netx

import (
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	_ "embed"
	"encoding/asn1"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"sync"
	"time"

	"msime/core/base/sjson"
)

// 数据来自 Cargo.lock 固定的 webpki-roots 1.0.11；生成器同时核对官方 crate 摘要、上游证书指纹与信任锚，不读取机器的系统根。
//
//go:embed roots/mozilla.pem
var pinnedRootPEM []byte

//go:embed roots/anchors.json
var pinnedRootManifest []byte

// 许可证随实际嵌入数据进入程序，保持原数据的分发条件。
//
//go:embed roots/LICENSE
var pinnedRootLicense string

type rootAnchor struct {
	CertificateSHA256 string `json:"certificate_sha256"`
	SubjectSHA256     string `json:"subject_sha256"`
	SPKISHA256        string `json:"spki_sha256"`
	NameConstraints   string `json:"name_constraints_der"`
}

type rootManifest struct {
	FormatVersion int          `json:"format_version"`
	Source        string       `json:"source"`
	CrateSHA256   string       `json:"crate_sha256"`
	SourceSHA256  string       `json:"source_sha256"`
	BundleSHA256  string       `json:"bundle_sha256"`
	LicenseSHA256 string       `json:"license_sha256"`
	Roots         []rootAnchor `json:"roots"`
}

var compiledRootPool = sync.OnceValues(func() (*x509.CertPool, error) {
	roots, err := parsePinnedRoots(pinnedRootPEM, pinnedRootManifest)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	for _, root := range roots {
		pool.AddCert(root)
	}
	return pool, nil
})

func defaultRootPool() (*x509.CertPool, error) {
	pool, err := compiledRootPool()
	if err != nil {
		return nil, err
	}
	return pool.Clone(), nil
}

func parsePinnedRoots(bundle, manifest []byte) ([]*x509.Certificate, error) {
	invalid := errors.New("invalid pinned TLS roots")
	var metadata rootManifest
	if err := sjson.Unmarshal(manifest, &metadata); err != nil {
		return nil, invalid
	}
	if metadata.FormatVersion != 1 || len(metadata.Roots) != 118 || metadata.Source != "https://static.crates.io/crates/webpki-roots/webpki-roots-1.0.11.crate" || metadata.CrateSHA256 != "f5f280bbb2b287bc8e7de7e3852945a0ff50d1bbcb5ed42b6c7a568c546df171" || metadata.SourceSHA256 != "ca823883bfe1d1225a74d34e7b57c754dc2e2a8dd990fdcba556c0f4f3563e90" || rootHash(bundle) != metadata.BundleSHA256 || rootHash([]byte(pinnedRootLicense)) != metadata.LicenseSHA256 {
		return nil, invalid
	}
	roots := make([]*x509.Certificate, 0, len(metadata.Roots))
	seen := make(map[string]bool, len(metadata.Roots))
	constraints := 0
	for _, anchor := range metadata.Roots {
		block, rest := pem.Decode(bundle)
		if block == nil || block.Type != "CERTIFICATE" || len(block.Headers) != 0 || rootHash(block.Bytes) != anchor.CertificateSHA256 || seen[anchor.CertificateSHA256] {
			return nil, invalid
		}
		bundle = rest
		seen[anchor.CertificateSHA256] = true
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil || rootSequenceHash(cert.RawSubject) != anchor.SubjectSHA256 || rootSequenceHash(cert.RawSubjectPublicKeyInfo) != anchor.SPKISHA256 {
			return nil, invalid
		}
		root := rootFromTrustAnchor(cert)
		if anchor.NameConstraints != "" {
			// 该固定版本唯一附加约束是 TUBITAK 的 .tr；未知约束拒绝加载，升级时必须重新审阅，不能静默丢弃。
			if anchor.NameConstraints != "a007300582032e7472" {
				return nil, invalid
			}
			der, _ := hex.DecodeString(anchor.NameConstraints)
			value, err := asn1.Marshal(asn1.RawValue{Tag: asn1.TagSequence, IsCompound: true, Bytes: der})
			if err != nil {
				return nil, invalid
			}
			root.PermittedDNSDomains = []string{".tr"}
			root.PermittedDNSDomainsCritical = true
			root.Extensions = []pkix.Extension{{Id: asn1.ObjectIdentifier{2, 5, 29, 30}, Critical: true, Value: value}}
			constraints++
		}
		roots = append(roots, root)
	}
	if len(bundle) != 0 || constraints != 1 {
		return nil, invalid
	}
	return roots, nil
}

// webpki 的信任锚只保留 subject、SPKI 与显式附加约束，不以根证书自己的有效期、路径长度、用途或自签名作为额外条件。Go 仍完整验证叶子和中间证书；这里只按同一信任锚语义表示已经固定的根。
func rootFromTrustAnchor(cert *x509.Certificate) *x509.Certificate {
	return &x509.Certificate{
		Raw: cert.Raw, RawSubject: cert.RawSubject, RawSubjectPublicKeyInfo: cert.RawSubjectPublicKeyInfo,
		Subject: cert.Subject, PublicKey: cert.PublicKey, PublicKeyAlgorithm: cert.PublicKeyAlgorithm,
		Version: 3, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign, MaxPathLen: -1,
		NotAfter: time.Date(9999, time.December, 31, 23, 59, 59, 0, time.UTC),
	}
}

func rootHash(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

func rootSequenceHash(data []byte) string {
	var value asn1.RawValue
	rest, err := asn1.Unmarshal(data, &value)
	if err != nil || len(rest) != 0 || value.Class != asn1.ClassUniversal || value.Tag != asn1.TagSequence || !value.IsCompound {
		return ""
	}
	return rootHash(value.Bytes)
}
