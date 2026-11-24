package mail

import (
	"bufio"
	"context"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	netmail "net/mail"
	"net/textproto"
	"strings"
	"testing"
)

// fakeServer accepts one SMTP session in plain mode and returns the DATA payload.
func fakeServer(t *testing.T) (port int, data <-chan string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	ch := make(chan string, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		tp := textproto.NewConn(c)
		tp.PrintfLine("220 fake ESMTP")
		for {
			line, err := tp.ReadLine()
			if err != nil {
				return
			}
			switch cmd := strings.ToUpper(line); {
			case strings.HasPrefix(cmd, "EHLO"):
				tp.PrintfLine("250 fake")
			case strings.HasPrefix(cmd, "DATA"):
				tp.PrintfLine("354 go")
				b, _ := io.ReadAll(tp.DotReader())
				ch <- string(b)
				tp.PrintfLine("250 ok")
			case strings.HasPrefix(cmd, "QUIT"):
				tp.PrintfLine("221 bye")
				return
			default:
				tp.PrintfLine("250 ok")
			}
		}
	}()
	return l.Addr().(*net.TCPAddr).Port, ch
}

func TestSMTPNone(t *testing.T) {
	port, data := fakeServer(t)
	s := NewSMTP(SMTPOptions{Host: "127.0.0.1", Port: port, TLS: "none", From: "noreply@example.org"})
	m := Message{To: "ann@example.com", Subject: "Grüße from Dojo", Body: "Hello ü\nhttps://x.example/verify-email?token=a=b\n"}
	if err := s.Send(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	got, err := netmail.ReadMessage(bufio.NewReader(strings.NewReader(<-data)))
	if err != nil {
		t.Fatal(err)
	}
	raw := got.Header.Get("Subject")
	if !strings.HasPrefix(raw, "=?utf-8?q?") {
		t.Errorf("subject not Q-encoded: %q", raw)
	}
	if dec, _ := new(mime.WordDecoder).DecodeHeader(raw); dec != m.Subject {
		t.Errorf("subject = %q", dec)
	}
	for k, want := range map[string]string{
		"To": "<ann@example.com>", "From": "<noreply@example.org>",
		"Content-Transfer-Encoding": "quoted-printable", "Mime-Version": "1.0",
	} {
		if v := got.Header.Get(k); !strings.Contains(v, want) {
			t.Errorf("%s = %q, want %q", k, v, want)
		}
	}
	for _, k := range []string{"Date", "Message-Id"} {
		if got.Header.Get(k) == "" {
			t.Errorf("missing %s", k)
		}
	}
	body, _ := io.ReadAll(quotedprintable.NewReader(got.Body))
	if strings.ReplaceAll(string(body), "\r\n", "\n") != m.Body {
		t.Errorf("body = %q", body)
	}
}

func TestStartTLSRequired(t *testing.T) {
	port, _ := fakeServer(t) // offers no STARTTLS
	s := NewSMTP(SMTPOptions{Host: "127.0.0.1", Port: port, TLS: "starttls", From: "noreply@example.org"})
	if err := s.Send(context.Background(), Message{To: "a@example.com", Subject: "s", Body: "b"}); err == nil {
		t.Fatal("want error when STARTTLS is not offered")
	}
}

func TestMessagesContainLink(t *testing.T) {
	const link = "https://x.example/t?token=abc"
	for name, m := range map[string]Message{
		"verify": VerifyEmail("a@b.c", "Dojo", link), "reset": ResetPassword("a@b.c", "Dojo", link),
		"invite": Invite("a@b.c", "Dojo", link), "existing": SignupExisting("a@b.c", "Dojo", link),
		"approved": Approved("a@b.c", "Dojo", link),
	} {
		if !strings.Contains(m.Body, link) || !strings.Contains(m.Subject, "Dojo") || m.To != "a@b.c" {
			t.Errorf("%s: %+v", name, m)
		}
	}
}
