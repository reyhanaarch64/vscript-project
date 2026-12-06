package engine

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMailModuleIsExplicitAndValidatesConfig(t *testing.T) {
	err := Run(`
import std from "std:mail";
std.mail.send({
    "host": "smtp.example.com",
    "from": "sender@example.com",
    "to": "recipient@example.com",
    "subject": "hello"
});
`, "mail-missing-body.gts")
	if err == nil || !strings.Contains(err.Error(), "requires text or html") {
		t.Fatalf("expected mail module validation error, got %v", err)
	}
	if err := Run(`std.mail.send({});`, "mail-without-import.gts"); err == nil {
		t.Fatal("std.mail should require an explicit import")
	}
}

func TestMailConfigParsesRecipientsAndBoundedAttachments(t *testing.T) {
	attachmentPath := filepath.Join(t.TempDir(), "invoice.txt")
	if err := os.WriteFile(attachmentPath, []byte("invoice"), 0600); err != nil {
		t.Fatal(err)
	}
	config, err := parseMailConfig(map[string]interface{}{
		"host": "smtp.example.com", "from": "sender@example.com",
		"to":        []interface{}{"one@example.com", "Two <two@example.com>"},
		"subject":   "invoice",
		"text":      "attached",
		"port":      float64(587),
		"timeoutMs": float64(2500),
		"attachments": []interface{}{
			map[string]interface{}{"path": attachmentPath},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(config.recipients) != 2 || config.recipients[1].Address != "two@example.com" {
		t.Fatalf("unexpected recipients: %#v", config.recipients)
	}
	if len(config.attachments) != 1 {
		t.Fatalf("unexpected attachments: %#v", config.attachments)
	}
	attachmentType, _, err := mime.ParseMediaType(config.attachments[0].contentType)
	if config.attachments[0].filename != "invoice.txt" || err != nil ||
		attachmentType != "text/plain" || string(config.attachments[0].data) != "invoice" {
		t.Fatalf("unexpected attachment: %#v", config.attachments[0])
	}
	if config.timeout != 2500*time.Millisecond {
		t.Fatalf("unexpected timeout: %s", config.timeout)
	}

	if _, err := parseMailConfig(map[string]interface{}{
		"host": "smtp.example.com", "from": "sender@example.com",
		"to": "recipient@example.com", "subject": "hello", "text": "body",
		"username": "only-one",
	}); err == nil || !strings.Contains(err.Error(), "provided together") {
		t.Fatalf("expected paired credentials validation, got %v", err)
	}
}

func TestMailSendUsesSTARTTLSAndBuildsMultipartMessage(t *testing.T) {
	attachmentData := []byte{0, 1, 2, 253, 254, 255}
	attachmentPath := filepath.Join(t.TempDir(), "report.bin")
	if err := os.WriteFile(attachmentPath, attachmentData, 0600); err != nil {
		t.Fatal(err)
	}
	options := map[string]interface{}{
		"host": "127.0.0.1", "port": float64(0), "username": "mailer", "password": "secret",
		"from":    "Geats <sender@example.com>",
		"to":      []interface{}{"one@example.com", "Two <two@example.com>"},
		"subject": "Geats report ✓", "text": "plain body", "html": "<p>html body</p>",
		"attachments": []interface{}{map[string]interface{}{"path": attachmentPath}},
	}

	capture, roots, port := startTestSMTPServer(t, false)
	options["port"] = float64(port)
	config, err := parseMailConfig(options)
	if err != nil {
		t.Fatal(err)
	}
	message, err := buildMailMessage(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := sendSMTPMail(config, message, &tls.Config{RootCAs: roots}); err != nil {
		t.Fatal(err)
	}
	result := <-capture
	if result.err != nil {
		t.Fatal(result.err)
	}
	if !result.authenticated || len(result.recipients) != 2 {
		t.Fatalf("unexpected SMTP envelope: %#v", result)
	}

	parsed, err := mail.ReadMessage(bytes.NewReader(result.message))
	if err != nil {
		t.Fatal(err)
	}
	from, err := mail.ParseAddress(parsed.Header.Get("From"))
	if err != nil || from.Name != "Geats" || from.Address != "sender@example.com" {
		t.Fatalf("unexpected From header: %q, error %v", parsed.Header.Get("From"), err)
	}
	to, err := mail.ParseAddressList(parsed.Header.Get("To"))
	if err != nil || len(to) != 2 || to[0].Address != "one@example.com" || to[1].Name != "Two" ||
		to[1].Address != "two@example.com" {
		t.Fatalf("unexpected message headers: %#v", parsed.Header)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
	if err != nil || subject != "Geats report ✓" {
		t.Fatalf("unexpected subject %q, error %v", subject, err)
	}
	contentType, params, err := mime.ParseMediaType(parsed.Header.Get("Content-Type"))
	if err != nil || contentType != "multipart/mixed" {
		t.Fatalf("unexpected message content type %q: %v", contentType, err)
	}
	outer := multipart.NewReader(parsed.Body, params["boundary"])
	bodyPart, err := outer.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	bodyType, bodyParams, err := mime.ParseMediaType(bodyPart.Header.Get("Content-Type"))
	if err != nil || bodyType != "multipart/alternative" {
		t.Fatalf("expected multipart alternative body, got %q: %v", bodyType, err)
	}
	alternative := multipart.NewReader(bodyPart, bodyParams["boundary"])
	textPart, err := alternative.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	text, err := io.ReadAll(quotedprintable.NewReader(textPart))
	if err != nil || string(text) != "plain body" {
		t.Fatalf("unexpected text body %q, error %v", text, err)
	}
	htmlPart, err := alternative.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	html, err := io.ReadAll(quotedprintable.NewReader(htmlPart))
	if err != nil || string(html) != "<p>html body</p>" {
		t.Fatalf("unexpected HTML body %q, error %v", html, err)
	}
	attachmentPart, err := outer.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	disposition, dispositionParams, err := mime.ParseMediaType(attachmentPart.Header.Get("Content-Disposition"))
	if err != nil || disposition != "attachment" || dispositionParams["filename"] != "report.bin" {
		t.Fatalf("unexpected attachment disposition: %q, %v", attachmentPart.Header.Get("Content-Disposition"), err)
	}
	decoded, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, attachmentPart))
	if err != nil || !bytes.Equal(decoded, attachmentData) {
		t.Fatalf("unexpected attachment contents %v, error %v", decoded, err)
	}
}

func TestMailSendUsesImplicitTLSOnPort465(t *testing.T) {
	capture, roots, port := startTestSMTPServer(t, true)
	config, err := parseMailConfig(map[string]interface{}{
		"host": "127.0.0.1", "port": float64(port),
		"from": "sender@example.com", "to": "recipient@example.com",
		"subject": "status", "text": "sent",
	})
	if err != nil {
		t.Fatal(err)
	}
	message, err := buildMailMessage(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := sendSMTPMailWithTLSMode(config, message, &tls.Config{RootCAs: roots}, true); err != nil {
		t.Fatal(err)
	}
	result := <-capture
	if result.err != nil {
		t.Fatal(result.err)
	}
}

type testSMTPResult struct {
	message       []byte
	recipients    []string
	authenticated bool
	err           error
}

func startTestSMTPServer(t *testing.T, implicitTLS bool) (<-chan testSMTPResult, *x509.CertPool, int) {
	t.Helper()
	certificate, roots := testSMTPServerCertificate(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	result := make(chan testSMTPResult, 1)
	go func() {
		defer listener.Close()
		conn, err := listener.Accept()
		if err != nil {
			result <- testSMTPResult{err: err}
			return
		}
		defer conn.Close()
		capture := testSMTPResult{}
		encrypted := implicitTLS
		if implicitTLS {
			tlsConn := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{certificate}})
			if err := tlsConn.Handshake(); err != nil {
				result <- testSMTPResult{err: err}
				return
			}
			conn = tlsConn
		}
		reader := bufio.NewReader(conn)
		writer := bufio.NewWriter(conn)
		send := func(response string) error {
			if _, err := fmt.Fprint(writer, response+"\r\n"); err != nil {
				return err
			}
			return writer.Flush()
		}
		if err := send("220 localhost ESMTP"); err != nil {
			result <- testSMTPResult{err: err}
			return
		}
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				capture.err = err
				result <- capture
				return
			}
			command := strings.TrimSpace(line)
			upper := strings.ToUpper(command)
			switch {
			case strings.HasPrefix(upper, "EHLO "):
				if encrypted {
					if err := send("250-localhost"); err == nil {
						err = send("250 AUTH PLAIN")
					}
					if err != nil {
						capture.err = err
						result <- capture
						return
					}
				} else if err := send("250-localhost"); err == nil {
					err = send("250 STARTTLS")
					if err != nil {
						capture.err = err
						result <- capture
						return
					}
				} else {
					capture.err = err
					result <- capture
					return
				}
			case upper == "STARTTLS":
				if err := send("220 begin TLS"); err != nil {
					capture.err = err
					result <- capture
					return
				}
				tlsConn := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{certificate}})
				if err := tlsConn.Handshake(); err != nil {
					capture.err = err
					result <- capture
					return
				}
				conn, reader, writer, encrypted = tlsConn, bufio.NewReader(tlsConn), bufio.NewWriter(tlsConn), true
			case strings.HasPrefix(upper, "AUTH PLAIN"):
				parts := strings.Fields(command)
				if len(parts) != 3 {
					if err := send("334"); err != nil {
						capture.err = err
						result <- capture
						return
					}
					line, err = reader.ReadString('\n')
					if err != nil {
						capture.err = err
						result <- capture
						return
					}
					parts = []string{"AUTH", "PLAIN", strings.TrimSpace(line)}
				}
				payload, err := base64.StdEncoding.DecodeString(parts[2])
				if err != nil || string(payload) != "\x00mailer\x00secret" {
					capture.err = fmt.Errorf("unexpected AUTH PLAIN payload: %q", payload)
					result <- capture
					return
				}
				capture.authenticated = true
				if err := send("235 authenticated"); err != nil {
					capture.err = err
					result <- capture
					return
				}
			case strings.HasPrefix(upper, "RCPT TO:"):
				capture.recipients = append(capture.recipients, command)
				if err := send("250 recipient accepted"); err != nil {
					capture.err = err
					result <- capture
					return
				}
			case strings.HasPrefix(upper, "MAIL FROM:"):
				if err := send("250 sender accepted"); err != nil {
					capture.err = err
					result <- capture
					return
				}
			case upper == "DATA":
				if err := send("354 send message"); err != nil {
					capture.err = err
					result <- capture
					return
				}
				var message bytes.Buffer
				for {
					line, err := reader.ReadString('\n')
					if err != nil {
						capture.err = err
						result <- capture
						return
					}
					if line == ".\r\n" {
						break
					}
					message.WriteString(line)
				}
				capture.message = message.Bytes()
				if err := send("250 queued"); err != nil {
					capture.err = err
					result <- capture
					return
				}
			case upper == "QUIT":
				capture.err = send("221 goodbye")
				result <- capture
				return
			default:
				capture.err = fmt.Errorf("unexpected SMTP command %q", command)
				result <- capture
				return
			}
		}
	}()
	return result, roots, listener.Addr().(*net.TCPAddr).Port
}

func testSMTPServerCertificate(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		NotBefore:    time.Now().Add(-time.Minute),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certificatePEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	certificate, err := tls.X509KeyPair(certificatePEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	return certificate, roots
}
