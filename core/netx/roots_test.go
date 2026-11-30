package netx

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"errors"
	"math/big"
	"slices"
	"testing"
	"time"

	"msime/core/base/sjson"
)

func TestPinnedRootsMatchEveryLockedRustAnchor(t *testing.T) {
	roots, err := parsePinnedRoots(pinnedRootPEM, pinnedRootManifest)
	if err != nil || len(roots) != 118 {
		t.Fatalf("roots = %d, %v", len(roots), err)
	}
	var metadata rootManifest
	if err := sjson.Unmarshal(pinnedRootManifest, &metadata); err != nil {
		t.Fatal(err)
	}
	constrained := 0
	for i, root := range roots {
		anchor := metadata.Roots[i]
		if rootHash(root.Raw) != anchor.CertificateSHA256 || rootSequenceHash(root.RawSubject) != anchor.SubjectSHA256 || rootSequenceHash(root.RawSubjectPublicKeyInfo) != anchor.SPKISHA256 {
			t.Fatalf("anchor %d changed", i)
		}
		if !root.NotBefore.IsZero() || root.NotAfter.Year() != 9999 || !root.IsCA || root.MaxPathLen != -1 || root.KeyUsage != x509.KeyUsageCertSign {
			t.Fatalf("root %d retained certificate restrictions absent from a webpki trust anchor", i)
		}
		if anchor.NameConstraints != "" {
			constrained++
			if !slices.Equal(root.PermittedDNSDomains, []string{".tr"}) || !root.PermittedDNSDomainsCritical || len(root.Extensions) != 1 || !root.Extensions[0].Id.Equal(asn1.ObjectIdentifier{2, 5, 29, 30}) {
				t.Fatal("lost Mozilla-applied TUBITAK constraint")
			}
		} else if len(root.Extensions) != 0 || len(root.PermittedDNSDomains) != 0 {
			t.Fatalf("unexpected constraints on anchor %d", i)
		}
	}
	if constrained != 1 {
		t.Fatal(constrained)
	}
}

func TestPinnedRootsRejectDamagedOrUnreviewedData(t *testing.T) {
	var original rootManifest
	if err := sjson.Unmarshal(pinnedRootManifest, &original); err != nil {
		t.Fatal(err)
	}
	for _, mutation := range []string{"source", "bundle", "subject", "spki", "constraint", "count", "duplicate", "license"} {
		t.Run(mutation, func(t *testing.T) {
			changed := original
			changed.Roots = slices.Clone(original.Roots)
			bundle := slices.Clone(pinnedRootPEM)
			switch mutation {
			case "source":
				changed.SourceSHA256 = "unreviewed"
			case "bundle":
				bundle[len(bundle)/2] ^= 1
			case "subject":
				changed.Roots[0].SubjectSHA256 = "unreviewed"
			case "spki":
				changed.Roots[0].SPKISHA256 = "unreviewed"
			case "constraint":
				changed.Roots[0].NameConstraints = "a000"
			case "count":
				changed.Roots = changed.Roots[1:]
			case "duplicate":
				changed.Roots[1] = changed.Roots[0]
			case "license":
				changed.LicenseSHA256 = "unreviewed"
			}
			manifest, err := sjson.Marshal(changed)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := parsePinnedRoots(bundle, manifest); err == nil {
				t.Fatal("accepted unreviewed root data")
			}
		})
	}
}

func TestTrustAnchorSemanticsStillVerifyLeafAndIntermediate(t *testing.T) {
	now := time.Date(2026, time.November, 18, 0, 0, 0, 0, time.UTC)
	key := rootTestKey(t)
	rootTemplate := rootTestTemplate("synthetic root", now)
	rootTemplate.NotAfter = now.Add(-time.Hour)
	rootTemplate.MaxPathLen, rootTemplate.MaxPathLenZero = 0, true
	rootTemplate.KeyUsage = x509.KeyUsageDigitalSignature
	root := rootTestSign(t, rootTemplate, rootTemplate, &key.PublicKey, key)
	intermediateKey := rootTestKey(t)
	intermediate := rootTestSign(t, rootTestTemplate("synthetic intermediate", now), root, &intermediateKey.PublicKey, key)
	leafTemplate := rootTestTemplate("synthetic leaf", now)
	leafTemplate.IsCA = false
	leafTemplate.KeyUsage = x509.KeyUsageDigitalSignature
	leafTemplate.DNSNames = []string{"synthetic.example"}
	leaf := rootTestSign(t, leafTemplate, intermediate, &rootTestKey(t).PublicKey, intermediateKey)
	intermediates := x509.NewCertPool()
	intermediates.AddCert(intermediate)
	pool := x509.NewCertPool()
	pool.AddCert(rootFromTrustAnchor(root))
	opts := x509.VerifyOptions{Roots: pool, Intermediates: intermediates, CurrentTime: now, DNSName: "synthetic.example"}
	if _, err := leaf.Verify(opts); err != nil {
		t.Fatalf("trust anchor incorrectly inherited root certificate restrictions: %v", err)
	}
	opts.DNSName = "other.example"
	if _, err := leaf.Verify(opts); err == nil {
		t.Fatal("accepted incorrect leaf hostname")
	}
	opts.DNSName = "synthetic.example"
	leafTemplate.NotAfter = now.Add(-time.Minute)
	expired := rootTestSign(t, leafTemplate, intermediate, &rootTestKey(t).PublicKey, intermediateKey)
	if _, err := expired.Verify(opts); err == nil {
		t.Fatal("accepted expired leaf")
	}
	expiredIntermediateTemplate := rootTestTemplate("synthetic intermediate", now)
	expiredIntermediateTemplate.NotAfter = now.Add(-time.Minute)
	expiredIntermediate := rootTestSign(t, expiredIntermediateTemplate, root, &intermediateKey.PublicKey, key)
	opts.Intermediates = x509.NewCertPool()
	opts.Intermediates.AddCert(expiredIntermediate)
	if _, err := leaf.Verify(opts); err == nil {
		t.Fatal("accepted expired intermediate")
	}
	opts.Intermediates = intermediates
	opts.Roots = x509.NewCertPool()
	if _, err := leaf.Verify(opts); err == nil {
		t.Fatal("accepted an untrusted issuer")
	}
}

func TestMozillaConstraintIsEnforcedForEverySANInTheChain(t *testing.T) {
	roots, err := parsePinnedRoots(pinnedRootPEM, pinnedRootManifest)
	if err != nil {
		t.Fatal(err)
	}
	var constraint *x509.Certificate
	for _, root := range roots {
		if len(root.PermittedDNSDomains) != 0 {
			constraint = root
		}
	}
	if constraint == nil {
		t.Fatal("missing root constraint")
	}
	now := time.Date(2026, time.November, 18, 0, 0, 0, 0, time.UTC)
	key := rootTestKey(t)
	template := rootTestTemplate("synthetic constrained root", now)
	root := rootFromTrustAnchor(rootTestSign(t, template, template, &key.PublicKey, key))
	root.Extensions = slices.Clone(constraint.Extensions)
	root.PermittedDNSDomains = slices.Clone(constraint.PermittedDNSDomains)
	root.PermittedDNSDomainsCritical = constraint.PermittedDNSDomainsCritical
	pool := x509.NewCertPool()
	pool.AddCert(root)
	for _, test := range []struct {
		names []string
		allow bool
	}{{[]string{"valid.tr"}, true}, {[]string{"sub.valid.tr"}, true}, {[]string{"outside.example"}, false}, {[]string{"tr"}, false}, {[]string{"valid.tr", "outside.example"}, false}} {
		leafTemplate := rootTestTemplate("synthetic leaf", now)
		leafTemplate.IsCA = false
		leafTemplate.DNSNames = test.names
		leaf := rootTestSign(t, leafTemplate, root, &rootTestKey(t).PublicKey, key)
		_, err := leaf.Verify(x509.VerifyOptions{Roots: pool, CurrentTime: now, DNSName: test.names[0]})
		if (err == nil) != test.allow {
			t.Fatalf("SAN %v: %v", test.names, err)
		}
		if !test.allow {
			var invalid x509.CertificateInvalidError
			if !errors.As(err, &invalid) || invalid.Reason != x509.CANotAuthorizedForThisName {
				t.Fatalf("wrong constraint error: %v", err)
			}
		}
	}
}

func TestDefaultRootPoolsAreIndependentAndContainNoImplicitSystemRoots(t *testing.T) {
	a, err := defaultRootPool()
	if err != nil {
		t.Fatal(err)
	}
	b, err := defaultRootPool()
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Subjects()) != 118 || len(b.Subjects()) != 118 {
		t.Fatal("root set differs from the pinned bundle")
	}
	key := rootTestKey(t)
	template := rootTestTemplate("synthetic extra root", time.Now())
	a.AddCert(rootTestSign(t, template, template, &key.PublicKey, key))
	if len(a.Subjects()) != 119 || len(b.Subjects()) != 118 {
		t.Fatal("client mutated the process root set")
	}
}

func rootTestKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func rootTestTemplate(name string, now time.Time) *x509.Certificate {
	return &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, NotBefore: now.Add(-2 * time.Hour), NotAfter: now.Add(2 * time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, MaxPathLen: -1}
}

func rootTestSign(t *testing.T, template, parent *x509.Certificate, public *ecdsa.PublicKey, signer *ecdsa.PrivateKey) *x509.Certificate {
	t.Helper()
	der, err := x509.CreateCertificate(rand.Reader, template, parent, public, signer)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return cert
}
