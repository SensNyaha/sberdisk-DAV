// A local mock API used ONLY for end-to-end rclone plugin + FUSE testing.
// It uses a private ephemeral TLS certificate and requires a dummy cookie.
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const token = "rclone-fixture-only-not-a-real-jwt"
const hello = "go-sberdisk native plugin fixture\n"
const nested = "nested file served via rclone plugin\n"

func main() {
	mockDir := os.Getenv("SBERDISK_MOCK_DIR")
	if mockDir == "" {
		mockDir = "/tmp/sberdisk-mock"
	}
	if err := os.MkdirAll(mockDir, 0700); err != nil {
		log.Fatal(err)
	}
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		log.Fatal(err)
	}
	now := time.Now()
	caTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "ephemeral test CA"},
		NotBefore: now.Add(-time.Minute), NotAfter: now.Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	if err != nil {
		log.Fatal(err)
	}
	ca, err := x509.ParseCertificate(caDER)
	if err != nil {
		log.Fatal(err)
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		log.Fatal(err)
	}
	leaf := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "apigw.sberdisk.ru"},
		DNSNames: []string{"apigw.sberdisk.ru"}, NotBefore: now.Add(-time.Minute),
		NotAfter: now.Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, ca, &leafKey.PublicKey, caKey)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mockDir, "ca.pem"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}), 0600); err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		cookie, e := r.Cookie("Authorization")
		if e != nil || cookie.Value != token {
			w.WriteHeader(401)
			return
		}
		if r.Method != "GET" {
			w.WriteHeader(405)
			return
		}
		switch r.URL.Path {
		case "/profile":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":{}}`)
		case "/files":
			w.Header().Set("Content-Type", "application/json")
			parent := r.URL.Query().Get("parent")
			if r.URL.Query().Get("page") != "1" {
				fmt.Fprint(w, `{"data":[],"meta":{"current_page":2,"last_page":1,"total":0}}`)
				return
			}
			switch strings.TrimSuffix(parent, "/") {
			case "":
				fmt.Fprintf(w, `{"data":[{"id":101,"name":"hello.txt","isFolder":false,"bytes":%d,"mimeType":"text/plain"},{"id":102,"name":"demo","isFolder":true}],"meta":{"current_page":1,"last_page":1,"total":2}}`, len(hello))
			case "/demo":
				fmt.Fprintf(w, `{"data":[{"id":103,"name":"nested.txt","isFolder":false,"bytes":%d,"mimeType":"text/plain"}],"meta":{"current_page":1,"last_page":1,"total":1}}`, len(nested))
			default:
				w.WriteHeader(404)
			}
		case "/download/file/101":
			send(w, r, hello)
		case "/download/file/103":
			send(w, r, nested)
		default:
			w.WriteHeader(404)
		}
	})
	listener, err := net.Listen("tcp", "127.0.0.1:443")
	if err != nil {
		log.Fatal(err)
	}
	server := http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	fmt.Println("TEST_MOCK_READY")
	log.Fatal(server.Serve(tls.NewListener(listener, &tls.Config{
		MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{{Certificate: [][]byte{leafDER, caDER}, PrivateKey: leafKey}},
	})))
}
func send(w http.ResponseWriter, r *http.Request, body string) {
	raw := []byte(body)
	w.Header().Set("Accept-Ranges", "bytes")
	if rng := r.Header.Get("Range"); rng != "" {
		start, end, ok := byteRange(rng, len(raw))
		if !ok {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", len(raw)))
			w.WriteHeader(416)
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(raw)))
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(206)
		_, _ = w.Write(raw[start : end+1])
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	_, _ = w.Write(raw)
}

func byteRange(header string, size int) (start, end int, ok bool) {
	if size < 0 || !strings.HasPrefix(header, "bytes=") {
		return 0, 0, false
	}
	spec := strings.TrimPrefix(header, "bytes=")
	if strings.Contains(spec, ",") {
		return 0, 0, false
	}
	first, last, found := strings.Cut(spec, "-")
	if !found {
		return 0, 0, false
	}
	if first == "" {
		suffix, err := strconv.Atoi(last)
		if err != nil || suffix <= 0 || size == 0 {
			return 0, 0, false
		}
		start = max(0, size-suffix)
		return start, size - 1, true
	}
	start, err := strconv.Atoi(first)
	if err != nil || start < 0 || start >= size {
		return 0, 0, false
	}
	end = size - 1
	if last != "" {
		end, err = strconv.Atoi(last)
		if err != nil || end < start {
			return 0, 0, false
		}
		if end >= size {
			end = size - 1
		}
	}
	return start, end, true
}
