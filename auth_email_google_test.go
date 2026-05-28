package main

import "testing"

func TestApplyGoogleLinkAfterEmailVerifyLocked(t *testing.T) {
	user := &User{ID: "u1", Role: "seller"}
	applyGoogleLinkAfterEmailVerifyLocked(user, "seller@gmail.com")
	if !user.GoogleEmailLinked {
		t.Fatal("expected google_email_linked for verified gmail")
	}
	applyGoogleLinkAfterEmailVerifyLocked(user, "seller@yahoo.com")
	if user.GoogleEmailLinked {
		t.Fatal("expected google_email_linked cleared for non-gmail")
	}
}

func TestUserHasGoogleLogin(t *testing.T) {
	if userHasGoogleLogin(&User{GoogleID: "123"}) != true {
		t.Fatal("oauth google id")
	}
	if userHasGoogleLogin(&User{GoogleEmailLinked: true, EmailVerified: true, Email: "a@gmail.com"}) != true {
		t.Fatal("gmail verified link")
	}
	if userHasGoogleLogin(&User{GoogleEmailLinked: true, EmailVerified: true, Email: "a@yahoo.com"}) {
		t.Fatal("yahoo should not count")
	}
}
