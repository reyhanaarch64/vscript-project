package engine

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	defaultMailPort       = 587
	defaultMailTimeout    = 30 * time.Second
	maxMailTimeout        = 5 * time.Minute
	maxMailAttachments    = 20
	maxMailAttachmentSize = 10 << 20
	maxMailTotalFileSize  = 20 << 20
)

type mailConfig struct {
	host        string
	port        int
	username    string
	password    string
	from        mail.Address
	recipients  []mail.Address
	subject     string
	text        *string
	html        *string
	attachments []mailAttachment
	timeout     time.Duration
}

type mailAttachment struct {
	filename    string
	contentType string
	data        []byte
}

type mailBody struct {
	contentType      string
	transferEncoding string
	data             []byte
}

func mailModule() map[string]interface{} {
	return map[string]interface{}{"send": mailSendBuiltin}
}

func mailSendBuiltin(args []interface{}) (interface{}, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("std.mail.send(config) requires 1 argument")
	}
	config, err := parseMailConfig(args[0])
	if err != nil {
		return nil, err
	}
	message, err := buildMailMessage(config)
	if err != nil {
		return nil, err
	}
	if err := sendSMTPMail(config, message, nil); err != nil {
		return nil, err
	}
	return nil, nil
}

func parseMailConfig(value interface{}) (mailConfig, error) {
	options, ok := value.(map[string]interface{})
	if !ok {
		return mailConfig{}, fmt.Errorf("std.mail.send() config must be an object")
	}
	allowed := map[string]bool{
		"host": true, "port": true, "username": true, "password": true,
		"from": true, "to": true, "subject": true, "text": true, "html": true,
		"attachments": true, "timeoutMs": true,
	}
	for name := range options {
		if !allowed[name] {
			return mailConfig{}, fmt.Errorf("unknown std.mail.send() config field %q", name)
		}
	}

	var config mailConfig
	config.port = defaultMailPort
	config.timeout = defaultMailTimeout
	var err error
	if config.host, err = requiredMailString(options, "host"); err != nil {
		return mailConfig{}, err
	}
	if strings.TrimSpace(config.host) != config.host || strings.ContainsAny(config.host, "\r\n/") {
		return mailConfig{}, fmt.Errorf("std.mail.send() host must be a hostname or IP address")
	}
	if value, ok := options["port"]; ok {
		config.port, err = positiveOptionInteger(value, "port", 65535)
		if err != nil {
			return mailConfig{}, fmt.Errorf("std.mail.send() port must be an integer between 1 and 65535")
		}
	}
	username, hasUsername := options["username"]
	password, hasPassword := options["password"]
	if hasUsername != hasPassword {
		return mailConfig{}, fmt.Errorf("std.mail.send() username and password must be provided together")
	}
	if hasUsername {
		var ok bool
		config.username, ok = username.(string)
		if !ok || config.username == "" {
			return mailConfig{}, fmt.Errorf("std.mail.send() username must be a non-empty string")
		}
		config.password, ok = password.(string)
		if !ok {
			return mailConfig{}, fmt.Errorf("std.mail.send() password must be a string")
		}
	}
	from, err := requiredMailString(options, "from")
	if err != nil {
		return mailConfig{}, err
	}
	if config.from, err = parseMailAddress(from, "from"); err != nil {
		return mailConfig{}, err
	}
	if config.recipients, err = parseMailRecipients(options["to"]); err != nil {
		return mailConfig{}, err
	}
	if config.subject, err = requiredMailString(options, "subject"); err != nil {
		return mailConfig{}, err
	}
	if strings.ContainsAny(config.subject, "\r\n") {
		return mailConfig{}, fmt.Errorf("std.mail.send() subject must not contain line breaks")
	}
	if value, ok := options["text"]; ok {
		text, ok := value.(string)
		if !ok {
			return mailConfig{}, fmt.Errorf("std.mail.send() text must be a string")
		}
		config.text = &text
	}
	if value, ok := options["html"]; ok {
		html, ok := value.(string)
		if !ok {
			return mailConfig{}, fmt.Errorf("std.mail.send() html must be a string")
		}
		config.html = &html
	}
	if config.text == nil && config.html == nil {
		return mailConfig{}, fmt.Errorf("std.mail.send() requires text or html")
	}
	if value, ok := options["timeoutMs"]; ok {
		milliseconds, err := positiveOptionInteger(value, "timeoutMs", int(maxMailTimeout/time.Millisecond))
		if err != nil {
			return mailConfig{}, fmt.Errorf("std.mail.send() timeoutMs must be an integer between 1 and %d", int(maxMailTimeout/time.Millisecond))
		}
		config.timeout = time.Duration(milliseconds) * time.Millisecond
	}
	if value, ok := options["attachments"]; ok {
		config.attachments, err = parseMailAttachments(value)
		if err != nil {
			return mailConfig{}, err
		}
	}
	return config, nil
}

func requiredMailString(options map[string]interface{}, name string) (string, error) {
	value, exists := options[name]
	text, ok := value.(string)
	if !exists || !ok || text == "" {
		return "", fmt.Errorf("std.mail.send() %s must be a non-empty string", name)
	}
	return text, nil
}

func parseMailAddress(value, field string) (mail.Address, error) {
	address, err := mail.ParseAddress(value)
	if err != nil || address.Address == "" || strings.ContainsAny(address.Address, "\r\n") {
		return mail.Address{}, fmt.Errorf("std.mail.send() %s must be a valid email address", field)
	}
	return *address, nil
}

func parseMailRecipients(value interface{}) ([]mail.Address, error) {
	values, ok := arrayValues(value)
	if !ok {
		if recipient, isString := value.(string); isString {
			values = []interface{}{recipient}
		} else {
			return nil, fmt.Errorf("std.mail.send() to must be an email address or an array of email addresses")
		}
	}
	if len(values) == 0 {
		return nil, fmt.Errorf("std.mail.send() to must contain at least one recipient")
	}
	recipients := make([]mail.Address, len(values))
	for i, value := range values {
		text, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("std.mail.send() to item %d must be a string", i+1)
		}
		address, err := parseMailAddress(text, fmt.Sprintf("to item %d", i+1))
		if err != nil {
			return nil, err
		}
		recipients[i] = address
	}
	return recipients, nil
}

func parseMailAttachments(value interface{}) ([]mailAttachment, error) {
	values, ok := arrayValues(value)
	if !ok {
		return nil, fmt.Errorf("std.mail.send() attachments must be an array")
	}
	if len(values) > maxMailAttachments {
		return nil, fmt.Errorf("std.mail.send() supports at most %d attachments", maxMailAttachments)
	}
	attachments := make([]mailAttachment, 0, len(values))
	var totalSize int64
	for i, value := range values {
		options, ok := value.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("std.mail.send() attachment %d must be an object", i+1)
		}
		for name := range options {
			if name != "path" && name != "filename" && name != "contentType" {
				return nil, fmt.Errorf("unknown std.mail.send() attachment field %q", name)
			}
		}
		path, err := requiredMailString(options, "path")
		if err != nil {
			return nil, fmt.Errorf("std.mail.send() attachment %d: %w", i+1, err)
		}
		file, err := os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("std.mail.send() attachment %d: %w", i+1, err)
		}
		info, err := file.Stat()
		if err != nil {
			file.Close()
			return nil, fmt.Errorf("std.mail.send() attachment %d: %w", i+1, err)
		}
		if !info.Mode().IsRegular() {
			file.Close()
			return nil, fmt.Errorf("std.mail.send() attachment %d must be a regular file", i+1)
		}
		if info.Size() > maxMailAttachmentSize || totalSize+info.Size() > maxMailTotalFileSize {
			file.Close()
			return nil, fmt.Errorf("std.mail.send() attachments exceed the %d-byte per-file or %d-byte total limit", maxMailAttachmentSize, maxMailTotalFileSize)
		}
		data, readErr := io.ReadAll(io.LimitReader(file, maxMailAttachmentSize+1))
		closeErr := file.Close()
		if readErr != nil {
			return nil, fmt.Errorf("std.mail.send() attachment %d: %w", i+1, readErr)
		}
		if closeErr != nil {
			return nil, fmt.Errorf("std.mail.send() attachment %d: %w", i+1, closeErr)
		}
		if len(data) > maxMailAttachmentSize || totalSize+int64(len(data)) > maxMailTotalFileSize {
			return nil, fmt.Errorf("std.mail.send() attachments exceed the %d-byte per-file or %d-byte total limit", maxMailAttachmentSize, maxMailTotalFileSize)
		}
		totalSize += int64(len(data))

		filename := filepath.Base(path)
		if value, ok := options["filename"]; ok {
			filename, ok = value.(string)
			if !ok || filename == "" || strings.ContainsAny(filename, "\r\n/\\") {
				return nil, fmt.Errorf("std.mail.send() attachment %d filename must be a non-empty filename", i+1)
			}
		}
		contentType := mime.TypeByExtension(filepath.Ext(filename))
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		if value, ok := options["contentType"]; ok {
			contentType, ok = value.(string)
			if !ok || strings.ContainsAny(contentType, "\r\n") {
				return nil, fmt.Errorf("std.mail.send() attachment %d contentType must be a MIME type string", i+1)
			}
			if _, _, err := mime.ParseMediaType(contentType); err != nil {
				return nil, fmt.Errorf("std.mail.send() attachment %d contentType must be a valid MIME type", i+1)
			}
		}
		attachments = append(attachments, mailAttachment{
			filename: filename, contentType: contentType, data: data,
		})
	}
	return attachments, nil
}

func buildMailMessage(config mailConfig) ([]byte, error) {
	body, err := buildMailBody(config.text, config.html)
	if err != nil {
		return nil, err
	}
	var message bytes.Buffer
	fmt.Fprintf(&message, "From: %s\r\n", config.from.String())
	recipients := make([]string, len(config.recipients))
	for i, recipient := range config.recipients {
		recipients[i] = recipient.String()
	}
	fmt.Fprintf(&message, "To: %s\r\n", strings.Join(recipients, ", "))
	fmt.Fprintf(&message, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", config.subject))
	fmt.Fprintf(&message, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	fmt.Fprint(&message, "MIME-Version: 1.0\r\n")
	if len(config.attachments) == 0 {
		fmt.Fprintf(&message, "Content-Type: %s\r\n", body.contentType)
		if body.transferEncoding != "" {
			fmt.Fprintf(&message, "Content-Transfer-Encoding: %s\r\n", body.transferEncoding)
		}
		fmt.Fprint(&message, "\r\n")
		message.Write(body.data)
		return message.Bytes(), nil
	}

	mixed := multipart.NewWriter(&message)
	fmt.Fprintf(&message, "Content-Type: multipart/mixed; boundary=%q\r\n\r\n", mixed.Boundary())
	bodyHeader := make(textproto.MIMEHeader)
	bodyHeader.Set("Content-Type", body.contentType)
	if body.transferEncoding != "" {
		bodyHeader.Set("Content-Transfer-Encoding", body.transferEncoding)
	}
	bodyPart, err := mixed.CreatePart(bodyHeader)
	if err != nil {
		return nil, err
	}
	if _, err := bodyPart.Write(body.data); err != nil {
		return nil, err
	}
	for _, attachment := range config.attachments {
		header := make(textproto.MIMEHeader)
		header.Set("Content-Type", attachment.contentType)
		header.Set("Content-Transfer-Encoding", "base64")
		header.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{
			"filename": attachment.filename,
		}))
		part, err := mixed.CreatePart(header)
		if err != nil {
			return nil, err
		}
		encoder := base64.NewEncoder(base64.StdEncoding, part)
		if _, err := encoder.Write(attachment.data); err != nil {
			return nil, err
		}
		if err := encoder.Close(); err != nil {
			return nil, err
		}
		if _, err := io.WriteString(part, "\r\n"); err != nil {
			return nil, err
		}
	}
	if err := mixed.Close(); err != nil {
		return nil, err
	}
	return message.Bytes(), nil
}

func buildMailBody(text, html *string) (mailBody, error) {
	if text == nil && html == nil {
		return mailBody{}, fmt.Errorf("std.mail.send() requires text or html")
	}
	if text == nil || html == nil {
		content, subtype := text, "plain"
		if content == nil {
			content, subtype = html, "html"
		}
		var encoded bytes.Buffer
		writer := quotedprintable.NewWriter(&encoded)
		if _, err := io.WriteString(writer, *content); err != nil {
			return mailBody{}, err
		}
		if err := writer.Close(); err != nil {
			return mailBody{}, err
		}
		return mailBody{
			contentType:      "text/" + subtype + "; charset=utf-8",
			transferEncoding: "quoted-printable",
			data:             encoded.Bytes(),
		}, nil
	}

	var data bytes.Buffer
	alternative := multipart.NewWriter(&data)
	for _, item := range []struct {
		subtype string
		content string
	}{{"plain", *text}, {"html", *html}} {
		header := make(textproto.MIMEHeader)
		header.Set("Content-Type", "text/"+item.subtype+"; charset=utf-8")
		header.Set("Content-Transfer-Encoding", "quoted-printable")
		part, err := alternative.CreatePart(header)
		if err != nil {
			return mailBody{}, err
		}
		writer := quotedprintable.NewWriter(part)
		if _, err := io.WriteString(writer, item.content); err != nil {
			return mailBody{}, err
		}
		if err := writer.Close(); err != nil {
			return mailBody{}, err
		}
	}
	if err := alternative.Close(); err != nil {
		return mailBody{}, err
	}
	return mailBody{
		contentType: "multipart/alternative; boundary=" + alternative.Boundary(),
		data:        data.Bytes(),
	}, nil
}

func sendSMTPMail(config mailConfig, message []byte, tlsConfig *tls.Config) error {
	return sendSMTPMailWithTLSMode(config, message, tlsConfig, config.port == 465)
}

func sendSMTPMailWithTLSMode(config mailConfig, message []byte, customTLSConfig *tls.Config, implicitTLS bool) error {
	address := net.JoinHostPort(config.host, strconv.Itoa(config.port))
	ctx, cancel := context.WithTimeout(context.Background(), config.timeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		return fmt.Errorf("std.mail.send() could not connect to SMTP server: %w", err)
	}
	if err := conn.SetDeadline(time.Now().Add(config.timeout)); err != nil {
		conn.Close()
		return err
	}

	tlsConfig := &tls.Config{ServerName: config.host, MinVersion: tls.VersionTLS12}
	if customTLSConfig != nil {
		tlsConfig = customTLSConfig.Clone()
		tlsConfig.ServerName = config.host
		tlsConfig.MinVersion = tls.VersionTLS12
	}
	if implicitTLS {
		tlsConn := tls.Client(conn, tlsConfig)
		if err := tlsConn.Handshake(); err != nil {
			conn.Close()
			return fmt.Errorf("std.mail.send() TLS handshake failed: %w", err)
		}
		conn = tlsConn
	}
	client, err := smtp.NewClient(conn, config.host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("std.mail.send() SMTP connection failed: %w", err)
	}
	defer client.Close()

	if !implicitTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return fmt.Errorf("std.mail.send() SMTP server does not support required STARTTLS encryption")
		}
		if err := client.StartTLS(tlsConfig); err != nil {
			return fmt.Errorf("std.mail.send() STARTTLS failed: %w", err)
		}
	}
	if config.username != "" {
		auth := smtp.PlainAuth("", config.username, config.password, config.host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("std.mail.send() SMTP authentication failed: %w", err)
		}
	}
	if err := client.Mail(config.from.Address); err != nil {
		return fmt.Errorf("std.mail.send() SMTP sender rejected: %w", err)
	}
	for _, recipient := range config.recipients {
		if err := client.Rcpt(recipient.Address); err != nil {
			return fmt.Errorf("std.mail.send() SMTP recipient %q rejected: %w", recipient.Address, err)
		}
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("std.mail.send() SMTP server rejected message data: %w", err)
	}
	if _, err := writer.Write(message); err != nil {
		writer.Close()
		return fmt.Errorf("std.mail.send() failed to write email: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("std.mail.send() SMTP server rejected email: %w", err)
	}
	if err := client.Quit(); err != nil {
		return fmt.Errorf("std.mail.send() SMTP session did not close cleanly: %w", err)
	}
	return nil
}
