/*
SPDX-FileCopyrightText: Red Hat

SPDX-License-Identifier: Apache-2.0
*/

package utils

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"math/big"
	"net"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	configv1 "github.com/openshift/api/config/v1"
)

// This file proves the post-quantum (PQC) behavior of the TLS configuration
// produced from the cluster's TLS profile, using real TLS 1.3 handshakes.
//
// The OpenShift API contract (OCPBUGS-86050) requires components to honor the
// groups in the named TLS profiles from vendored openshift/api and to only
// *drop* groups they cannot support, never add groups. The regression this file
// guards is therefore:
//
//   - the current named profiles only allow X25519MLKEM768, so an ML-KEM-1024
//     client is rejected today (the upstream gap tracked by OCPBUGS-86050);
//   - once openshift/api adds SecP256r1MLKEM768 and SecP384r1MLKEM1024 to the
//     named profiles, the same code accepts them with no local change;
//   - a Custom profile's explicit groups are still enforced;
//   - a classical-only profile never negotiates a post-quantum group.
//
// Negative control (run out of band): GODEBUG=tlsmlkem=0 makes the default
// client stop offering X25519MLKEM768; the first spec must then fail.

const pqcTestServerName = "pqc-test.example.com"

// pqcTestKeyPair generates an in-memory ECDSA P-256 serving certificate.
func pqcTestKeyPair() tls.Certificate {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ExpectWithOffset(1, err).ToNot(HaveOccurred())

	template := &x509.Certificate{
		SerialNumber:          big.NewInt(time.Now().UnixNano()),
		DNSNames:              []string{pqcTestServerName},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	ExpectWithOffset(1, err).ToNot(HaveOccurred())

	return tls.Certificate{
		Certificate: [][]byte{certDER},
		PrivateKey:  key,
	}
}

// pqcServerConfig builds a server TLS config exactly as the operator does:
// start from the profile's spec and apply NewTLSConfiguratorFromProfile.
func pqcServerConfig(profile configv1.TLSProfileSpec, cert tls.Certificate) *tls.Config {
	cfg := &tls.Config{Certificates: []tls.Certificate{cert}}
	NewTLSConfiguratorFromProfile(profile)(cfg)
	return cfg
}

// pqcClientConfig builds a client that trusts cert and, when curves is
// non-nil, restricts the key shares it offers.
func pqcClientConfig(cert tls.Certificate, curves []tls.CurveID) *tls.Config {
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	ExpectWithOffset(1, err).ToNot(HaveOccurred())

	roots := x509.NewCertPool()
	roots.AddCert(leaf)

	return &tls.Config{
		RootCAs:          roots,
		ServerName:       pqcTestServerName,
		MinVersion:       tls.VersionTLS13,
		CurvePreferences: curves,
	}
}

// pqcTryHandshake completes a TLS handshake over a loopback TCP socket and
// returns the negotiated key exchange group.
//
// A real socket (not net.Pipe) is required: TLS 1.3 sends a dummy
// ChangeCipherSpec from both peers after a HelloRetryRequest, and an unbuffered
// in-memory pipe deadlocks when both sides write synchronously.
func pqcTryHandshake(serverCfg, clientCfg *tls.Config) (tls.CurveID, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("failed to listen: %w", err)
	}
	defer listener.Close() //nolint:errcheck

	serverErr := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			serverErr <- err
			return
		}
		defer conn.Close() //nolint:errcheck
		serverErr <- tls.Server(conn, serverCfg).Handshake()
	}()

	clientConn, err := tls.Dial("tcp", listener.Addr().String(), clientCfg)
	if err != nil {
		_ = listener.Close() // unblock Accept
		<-serverErr          //nolint:errcheck // drain the server result; the dial error is returned
		return 0, fmt.Errorf("failed to dial: %w", err)
	}
	defer clientConn.Close() //nolint:errcheck

	if serverHandshakeErr := <-serverErr; serverHandshakeErr != nil {
		return 0, serverHandshakeErr
	}
	return clientConn.ConnectionState().CurveID, nil
}

// pqcNamedProfile returns a copy of a built-in profile so tests can model an
// upstream expansion without mutating the shared configv1.TLSProfiles map.
func pqcNamedProfile(profileType configv1.TLSProfileType) configv1.TLSProfileSpec {
	spec := *configv1.TLSProfiles[profileType]
	spec.Ciphers = append([]string(nil), spec.Ciphers...)
	spec.Groups = append([]configv1.TLSGroup(nil), spec.Groups...)
	return spec
}

var _ = Describe("PQC key exchange from the cluster TLS profile", func() {
	var cert tls.Certificate
	var intermediate configv1.TLSProfileSpec

	BeforeEach(func() {
		cert = pqcTestKeyPair()
		intermediate = pqcNamedProfile(configv1.TLSProfileIntermediateType)
	})

	It("negotiates X25519MLKEM768 with the vendored named profile", func() {
		serverCfg := pqcServerConfig(intermediate, cert)
		clientCfg := pqcClientConfig(cert, nil)

		curve, err := pqcTryHandshake(serverCfg, clientCfg)
		Expect(err).ToNot(HaveOccurred())
		Expect(curve).To(Equal(tls.X25519MLKEM768))
	})

	It("rejects an ML-KEM-1024-only client today (upstream gap, OCPBUGS-86050)", func() {
		serverCfg := pqcServerConfig(intermediate, cert)
		clientCfg := pqcClientConfig(cert, []tls.CurveID{tls.SecP384r1MLKEM1024})

		_, err := pqcTryHandshake(serverCfg, clientCfg)
		Expect(err).To(HaveOccurred())
	})

	It("rejects a P-256 ML-KEM client today (upstream gap, OCPBUGS-86050)", func() {
		serverCfg := pqcServerConfig(intermediate, cert)
		clientCfg := pqcClientConfig(cert, []tls.CurveID{tls.SecP256r1MLKEM768})

		_, err := pqcTryHandshake(serverCfg, clientCfg)
		Expect(err).To(HaveOccurred())
	})

	It("accepts ML-KEM-1024 once the named profile includes it upstream", func() {
		// Models the openshift/api change tracked by OCPBUGS-86050; no local
		// operator change is needed for this to work.
		expanded := intermediate
		expanded.Groups = append(expanded.Groups,
			configv1.TLSGroupSecP256r1MLKEM768,
			configv1.TLSGroupSecP384r1MLKEM1024,
		)

		serverCfg := pqcServerConfig(expanded, cert)
		clientCfg := pqcClientConfig(cert, []tls.CurveID{tls.SecP384r1MLKEM1024})

		curve, err := pqcTryHandshake(serverCfg, clientCfg)
		Expect(err).ToNot(HaveOccurred())
		Expect(curve).To(Equal(tls.SecP384r1MLKEM1024))
	})

	It("honors an explicit Custom ML-KEM-1024 profile", func() {
		custom := configv1.TLSProfileSpec{
			MinTLSVersion: configv1.VersionTLS13,
			Ciphers:       []string{"TLS_AES_128_GCM_SHA256", "TLS_AES_256_GCM_SHA384"},
			Groups:        []configv1.TLSGroup{configv1.TLSGroupSecP384r1MLKEM1024},
		}

		serverCfg := pqcServerConfig(custom, cert)
		clientCfg := pqcClientConfig(cert, []tls.CurveID{tls.SecP384r1MLKEM1024})

		curve, err := pqcTryHandshake(serverCfg, clientCfg)
		Expect(err).ToNot(HaveOccurred())
		Expect(curve).To(Equal(tls.SecP384r1MLKEM1024))
	})

	It("still accepts a classical-only client", func() {
		serverCfg := pqcServerConfig(intermediate, cert)
		clientCfg := pqcClientConfig(cert, []tls.CurveID{tls.CurveP256})

		curve, err := pqcTryHandshake(serverCfg, clientCfg)
		Expect(err).ToNot(HaveOccurred())
		Expect(curve).To(Equal(tls.CurveP256))
	})

	It("does not negotiate ML-KEM when the profile is classical-only (downgrade control)", func() {
		classical := configv1.TLSProfileSpec{
			MinTLSVersion: configv1.VersionTLS13,
			Ciphers:       []string{"TLS_AES_128_GCM_SHA256", "TLS_AES_256_GCM_SHA384"},
			Groups:        []configv1.TLSGroup{configv1.TLSGroupSecP256r1},
		}

		serverCfg := pqcServerConfig(classical, cert)
		clientCfg := pqcClientConfig(cert, nil)

		curve, err := pqcTryHandshake(serverCfg, clientCfg)
		Expect(err).ToNot(HaveOccurred())
		Expect(curve).To(Equal(tls.CurveP256))
	})

	It("emits exactly the vendored named-profile groups (API contract)", func() {
		Expect(TLSGroupsToString(intermediate.Groups)).To(Equal(
			"X25519MLKEM768,X25519,secp256r1,secp384r1"))
	})
})
