package mail

import (
	"strings"
	"text/template"
)

// ponytail: English only; each text is a template of (Instance, Link).
var (
	verifyT = tpl("Verify your email for {{.Instance}}", `Welcome to {{.Instance}}.

Confirm your email address by opening this link (valid for 48 hours):

{{.Link}}

If you did not sign up, you can ignore this message.
`)
	resetT = tpl("Reset your {{.Instance}} password", `Someone asked to reset the password for your {{.Instance}} account.

Choose a new password with this link (valid for 1 hour):

{{.Link}}

If it was not you, you can ignore this message.
`)
	inviteT = tpl("You are invited to {{.Instance}}", `An account was created for you on {{.Instance}}.

Set your password with this link (valid for 7 days):

{{.Link}}
`)
	signupExistingT = tpl("Sign-up attempt on {{.Instance}}", `Someone tried to sign up on {{.Instance}} with this email address, which already has an account.

If it was you, set a new password here (valid for 1 hour):

{{.Link}}

Otherwise you can ignore this message.
`)
	approvedT = tpl("Your {{.Instance}} account was approved", `Your account on {{.Instance}} was approved.

Sign in here:

{{.Link}}
`)
)

type tplPair struct{ subject, body *template.Template }

func tpl(subject, body string) tplPair {
	return tplPair{template.Must(template.New("s").Parse(subject)), template.Must(template.New("b").Parse(body))}
}

func (p tplPair) msg(to, instance, link string) Message {
	data := struct{ Instance, Link string }{instance, link}
	var s, b strings.Builder
	if err := p.subject.Execute(&s, data); err != nil {
		panic(err) // string fields cannot fail
	}
	if err := p.body.Execute(&b, data); err != nil {
		panic(err)
	}
	return Message{To: to, Subject: s.String(), Body: b.String()}
}

func VerifyEmail(to, instance, link string) Message   { return verifyT.msg(to, instance, link) }
func ResetPassword(to, instance, link string) Message { return resetT.msg(to, instance, link) }
func Invite(to, instance, link string) Message        { return inviteT.msg(to, instance, link) }
func SignupExisting(to, instance, resetLink string) Message {
	return signupExistingT.msg(to, instance, resetLink)
}
func Approved(to, instance, signinLink string) Message {
	return approvedT.msg(to, instance, signinLink)
}
