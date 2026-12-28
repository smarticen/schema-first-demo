package biz

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"github.com/go-kratos/kratos/v3/errors"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type MailStore interface {
	IssueAction(context.Context, string, string, string) (bool, error)
	FinishAction(context.Context, string, string, string) error
}
type Letter struct{ To, Subject, Link string }

var inbox struct {
	sync.Mutex
	messages []Letter
}

func DevMailbox() bool { return os.Getenv("WIKI_DEV_MAIL") == "1" && os.Getenv("SMTP_HOST") == "" }
func LocalLetters() []Letter {
	inbox.Lock()
	defer inbox.Unlock()
	return append([]Letter{}, inbox.messages...)
}
func (work *Workspace) SendReset(ctx context.Context, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	token := rand.Text()
	send, err := work.store.IssueAction(ctx, email, "reset", digest(token))
	if err != nil || !send {
		return err
	}
	return Deliver(email, "reset", token)
}
func (work *Workspace) ResetSecret(ctx context.Context, token, replacement string) error {
	hash, err := verifier(replacement)
	if err != nil {
		return err
	}
	return work.store.FinishAction(ctx, "reset", digest(token), hash)
}
func Deliver(email, purpose, token string) error {
	subject := map[string]string{"invite": "加入知识空间", "reset": "重置密码"}[purpose]
	link := "/#" + purpose + "=" + token
	letter := Letter{email, subject, link}
	if DevMailbox() {
		inbox.Lock()
		defer inbox.Unlock()
		inbox.messages = append([]Letter{letter}, inbox.messages...)
		inbox.messages = inbox.messages[:min(100, len(inbox.messages))]
		return nil
	}
	if err := sendSMTP(letter); err != nil {
		return errors.ServiceUnavailable("MAIL_FAILED", "邮件发送失败，请检查 SMTP 配置后重试")
	}
	return nil
}
func smtpClient(host, port string) (*smtp.Client, error) {
	number, err := strconv.ParseUint(port, 10, 16)
	if err != nil || number == 0 {
		return nil, invalid("无效的 SMTP 端口")
	}
	addresses, err := net.LookupIP(host)
	if err != nil {
		return nil, err
	}
	if len(addresses) == 0 || !addresses[0].IsGlobalUnicast() {
		return nil, invalid("无效的 SMTP 主机")
	}
	destination := net.TCPAddr{IP: addresses[0], Port: int(number)}
	connection, err := net.DialTimeout("tcp", destination.String(), 3*time.Second)
	if err != nil {
		return nil, err
	}
	if err = connection.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		_ = connection.Close()
		return nil, err
	}
	config := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	if port == "465" {
		connection = tls.Client(connection, config)
	}
	client, err := smtp.NewClient(connection, host)
	if err != nil {
		_ = connection.Close()
		return nil, err
	}
	if port != "465" {
		if err = client.StartTLS(config); err != nil {
			_ = client.Close()
			return nil, err
		}
	}
	return client, nil
}
func sendSMTP(letter Letter) error {
	host, port := os.Getenv("SMTP_HOST"), os.Getenv("SMTP_PORT")
	if port == "" {
		port = "587"
	}
	from, err := mail.ParseAddress(os.Getenv("SMTP_FROM"))
	base := strings.TrimRight(os.Getenv("WIKI_PUBLIC_URL"), "/")
	if err != nil || host == "" || !strings.HasPrefix(base, "https://") {
		return invalid("SMTP 配置不完整")
	}
	client, err := smtpClient(host, port)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	if username := os.Getenv("SMTP_USER"); username != "" {
		if err = client.Auth(smtp.PlainAuth("", username, os.Getenv("SMTP_PASSWORD"), host)); err != nil {
			return err
		}
	}
	return postLetter(client, from.Address, base, letter)
}
func postLetter(client *smtp.Client, from, base string, letter Letter) error {
	if err := client.Mail(from); err != nil {
		return err
	}
	if err := client.Rcpt(letter.To); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	body := "From: " + from + "\r\nTo: " + letter.To + "\r\nSubject: " + mime.QEncoding.Encode("UTF-8", "Space Wiki · "+letter.Subject) + "\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n" + letter.Subject + "\r\n" + base + letter.Link + "\r\n"
	if _, err = writer.Write([]byte(body)); err != nil {
		return err
	}
	return writer.Close()
}
